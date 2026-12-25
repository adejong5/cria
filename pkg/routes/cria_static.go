// Cria: Built on Vikunja.
// Copyright 2026-present Cria contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package routes

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"

	"code.vikunja.io/api/pkg/config"
	webnext "code.vikunja.io/api/web-next"

	"github.com/labstack/echo/v5"
)

// criaClassicPrefix is where upstream's stock app is served: beside Cria's
// own, as a fallback for what that doesn't do yet. The stock app is built for
// this path (VIKUNJA_FRONTEND_BASE in the Dockerfile).
const criaClassicPrefix = "/classic"

// criaStatic serves Cria's web app at / and upstream's stock app under
// criaClassicPrefix. It takes the place of upstream's static() in
// setupStaticFrontendFilesHandler.
func criaStatic() echo.MiddlewareFunc {
	return criaStaticFrom(webnext.Files, static())
}

// criaStaticFrom is criaStatic over a given build of Cria's app (files under
// dist/) and a given handler for the stock app, which sees its requests
// without the prefix.
func criaStaticFrom(app fs.FS, classic echo.MiddlewareFunc) echo.MiddlewareFunc {
	assets := http.FS(app)
	index := &criaIndex{}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		classicNext := classic(next)

		return func(c *echo.Context) error {
			p := c.Request().URL.Path
			if strings.HasPrefix(p, "/api/") {
				return next(c)
			}

			if rest, ok := criaClassicPath(p); ok {
				return criaServeClassic(c, rest, classicNext)
			}

			// The path arrives decoded. "/"+ and Clean keep it inside dist/.
			name := path.Join(rootPath, path.Clean("/"+p))

			file, err := assets.Open(name)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			if err == nil {
				defer file.Close()

				info, err := file.Stat()
				if err != nil {
					return err
				}
				// The page is never sent as the file it is: it gets the
				// server's public URL first, below.
				if !info.IsDir() && name != path.Join(rootPath, indexFile) {
					// The stock app's files are cached under the same names.
					etag, err := generateEtag(file, "cria/"+name)
					if err != nil {
						return err
					}
					c.Set(staticAssetLogPathKey, "/"+strings.TrimPrefix(name, rootPath))
					criaServeFile(c, file, info, etag, strings.HasPrefix(name, rootPath+"assets/"))
					return nil
				}
			}

			// Not a file to send: a route of the server, or else one of the
			// app's.
			err = next(c)
			if err == nil {
				return nil
			}
			var he echo.HTTPStatusCoder
			if !errors.As(err, &he) || he.StatusCode() != http.StatusNotFound {
				return err
			}

			// A file of a build that is gone is not found: the page that
			// asks for a script must not get the app's HTML for it.
			if strings.HasPrefix(p, "/assets/") {
				return err
			}

			page, info, has, indexErr := index.load(assets)
			if indexErr != nil {
				return indexErr
			}
			if !has {
				// The server was built without Cria's app.
				return err
			}
			criaNotInAFrame(c)
			criaServeFile(c, strings.NewReader(page), info, "", false)
			return nil
		}
	}
}

// criaNotInAFrame tells the browser that the app's page is never shown
// inside another page. Some of its pages give something away at one press
// of a button (the one where an app is signed in, for a start), and a site
// that framed the app could put that button under a person's finger.
// Nothing frames Cria's app: the stock app under /classic is not touched.
func criaNotInAFrame(c *echo.Context) {
	header := c.Response().Header()
	header.Set("Content-Security-Policy", "frame-ancestors 'none'")
	// For browsers from before frame-ancestors.
	header.Set("X-Frame-Options", "DENY")
}

// criaServeFile answers with a file of the app. The build names everything
// under assets/ after its content, so those are kept for good; anything else
// (the page, the worker, the manifest, icons) is asked for again each time,
// and costs nothing when its etag still matches.
//
// Upstream's serveFile decides by content type, and misses scripts and styles
// since Go names their type with a charset.
func criaServeFile(c *echo.Context, file io.ReadSeeker, info fs.FileInfo, etag string, forGood bool) {
	header := c.Response().Header()
	header.Set("Vary", "Accept-Encoding")
	if etag != "" {
		header.Set("Etag", etag)
	}
	// Go doesn't know the type of a web app manifest, and would guess.
	if strings.HasSuffix(info.Name(), ".webmanifest") {
		header.Set("Content-Type", "application/manifest+json")
	}
	header.Set("Cache-Control", cacheControlNone)
	if forGood {
		header.Set("Cache-Control", cacheControlMax)
	}
	http.ServeContent(c.Response(), c.Request(), info.Name(), info.ModTime(), file)
}

// criaClassicPath reports whether a request is for the stock app, and its
// path there: "/classic/tasks/1" is "/tasks/1", "/classic" is "/".
// "/classical" is not the stock app's.
func criaClassicPath(p string) (rest string, ok bool) {
	rest, ok = strings.CutPrefix(p, criaClassicPrefix)
	if !ok || (rest != "" && !strings.HasPrefix(rest, "/")) {
		return "", false
	}
	if rest == "" {
		rest = "/"
	}
	return rest, true
}

// criaServeClassic hands a request to upstream's static handler with the
// prefix taken off, which is all that handler reads of it.
func criaServeClassic(c *echo.Context, rest string, classic echo.HandlerFunc) error {
	// The API has no second address under the prefix.
	if rest == "/api" || strings.HasPrefix(rest, "/api/") {
		return echo.ErrNotFound
	}

	original := c.Request()
	inner := original.Clone(original.Context())
	inner.URL.Path = rest
	inner.URL.RawPath = ""
	c.SetRequest(inner)
	defer c.SetRequest(original)

	return classic(c)
}

// criaIndex is the app's index.html with the server's public URL in it,
// made once.
type criaIndex struct {
	once sync.Once
	page string
	info fs.FileInfo
	has  bool
	err  error
}

func (i *criaIndex) load(assets http.FileSystem) (page string, info fs.FileInfo, has bool, err error) {
	i.once.Do(func() {
		file, err := assets.Open(path.Join(rootPath, indexFile))
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err != nil {
			i.err = err
			return
		}
		defer file.Close()

		if i.info, i.err = file.Stat(); i.err != nil {
			return
		}
		raw, err := io.ReadAll(file)
		if err != nil {
			i.err = err
			return
		}
		// The same marker as the stock app's index.html has.
		i.page = injectAPIURL(string(raw), config.ServicePublicURL.GetString())
		i.has = true
	})
	return i.page, i.info, i.has, i.err
}
