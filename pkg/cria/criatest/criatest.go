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

// Package criatest runs Cria's package tests on upstream's test database and
// fixtures, with Cria's tables migrated in.
package criatest

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"code.vikunja.io/api/pkg/config"
	"code.vikunja.io/api/pkg/events"
	"code.vikunja.io/api/pkg/files"
	"code.vikunja.io/api/pkg/i18n"
	"code.vikunja.io/api/pkg/log"
	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/user"
)

// Main sets up a test package the way upstream's model tests are set up (test
// config, the test database with upstream's fixtures, fake events), then runs
// the tests. models.SetupTests applies the Cria migrations linked into the
// test binary, so Cria's tables exist. Call it from TestMain:
//
//	func TestMain(m *testing.M) { criatest.Main(m) }
//
// Each test then starts from upstream's fixtures with db.LoadAndAssertFixtures(t),
// as upstream's tests do.
//
// The database is SQLite in memory, or the one configured through VIKUNJA_*
// variables when VIKUNJA_TESTS_USE_CONFIG=1, as for upstream's tests.
func Main(m *testing.M) {
	log.InitLogger()
	config.InitDefaultConfig()
	i18n.Init()
	files.InitTests()
	user.InitTests()
	models.SetupTests()
	events.Fake()

	os.Exit(m.Run())
}

// FirebaseCredentials writes a service-account file as the Firebase console
// does, for the project, with a key made for the test, and returns its path
// (the setting cria.push.fcm.credentialsfile). tokenURI is where the server
// signs in with it; empty for Google's, which a test must not reach.
func FirebaseCredentials(t *testing.T, project, tokenURI string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{
		"type":         "service_account",
		"project_id":   project,
		"client_email": "push@" + project + ".iam.gserviceaccount.com",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
	}
	if tokenURI != "" {
		fields["token_uri"] = tokenURI
	}
	file, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "service-account.json")
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
