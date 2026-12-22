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

package ai

import (
	"net/http"
	"net/url"
	"strings"
	"sync"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/utils"
)

// Server is a server on the administrator's network that Cria asks
// something of, as its settings name it: the model server, the
// speech-to-text server. Each has an address and the name of a model, and
// is off without them.
type Server struct {
	// The settings its address and its model's name are in.
	URL, Model config.Key
	// Log is what its lines in the log start with ("[Cria AI]"), and What
	// is what stays off without it ("AI").
	Log, What string

	warned   sync.Map
	clientMu sync.Mutex
	client   *http.Client
}

// BaseURL is the server's address without a trailing slash, or empty when
// none is set or it is no http address.
func (s *Server) BaseURL() string {
	raw := strings.TrimSuffix(strings.TrimSpace(s.URL.GetString()), "/")
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		s.warnOnce("url", "%s %s stays off: %s is not an http address", s.Log, s.What, s.URL)
		return ""
	}
	return raw
}

// ModelName is the name of the model that is asked for, or empty when none is set.
func (s *Server) ModelName() string { return strings.TrimSpace(s.Model.GetString()) }

// Enabled is true when the server has an address and the name of a model.
// There is no model that is asked by default: which one fits is the
// administrator's to say.
func (s *Server) Enabled() bool {
	if s.BaseURL() == "" {
		return false
	}
	if s.ModelName() == "" {
		s.warnOnce("model", "%s %s stays off: %s is set and %s is not", s.Log, s.What, s.URL, s.Model)
		return false
	}
	return true
}

func (s *Server) warnOnce(what, format string, args ...any) {
	if _, again := s.warned.LoadOrStore(what, true); !again {
		log.Errorf(format, args...)
	}
}

// Client is shared by all calls to the server. The address is the
// administrator's, and is meant to be on the local network: it needs no
// guard against private addresses. It has no time limit of its own: each
// call has one, and a model that has to be loaded first takes longer than
// a web request may.
func (s *Server) Client() *http.Client {
	s.clientMu.Lock()
	defer s.clientMu.Unlock()
	if s.client == nil {
		s.client = utils.NewUnguardedHTTPClient()
		s.client.Timeout = 0
	}
	return s.client
}

// StandIn points the server's settings at an address and a model, has
// every call use c (nil: a client of its own), and returns the way back.
// For tests only.
func (s *Server) StandIn(base, model string, c *http.Client) (restore func()) {
	oldURL, oldModel := s.URL.GetString(), s.Model.GetString()
	s.URL.Set(base)
	s.Model.Set(model)
	s.clientMu.Lock()
	oldClient := s.client
	s.client = c
	s.clientMu.Unlock()
	return func() {
		s.URL.Set(oldURL)
		s.Model.Set(oldModel)
		s.clientMu.Lock()
		s.client = oldClient
		s.clientMu.Unlock()
	}
}
