// Copyright 2016 Google, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

const (
	expectedStoreEnvVar = "DOCKER_CREDENTIAL_GCR_STORE"
	expectedEnvPath     = "whatever"
	expectedFilename    = "docker_credentials.json"
)

func TestDockerCredentialPath_RespectsEnvVar(t *testing.T) {
	old := os.Getenv(expectedStoreEnvVar)
	os.Setenv(expectedStoreEnvVar, expectedEnvPath)
	defer os.Setenv(expectedStoreEnvVar, old)

	result, err := dockerCredentialPath()

	if err != nil {
		t.Fatalf("Could not retrieve cred store path: %v", err)
	} else if result != expectedEnvPath {
		t.Fatalf("Expected store path to be: %s, was: %s", expectedStoreEnvVar, result)
	}
}

func TestDockerCredentialPath_Sanity(t *testing.T) {
	result, err := dockerCredentialPath()

	if err != nil {
		t.Fatalf("Could not retrieve cred store path: %v", err)
	} else if !strings.HasSuffix(result, expectedFilename) {
		t.Fatalf("Expected store path to end with: %s, was: %s", expectedFilename, result)
	}
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Errorf("mode of %s = %#o, want %#o", path, got, want)
	}
}

func testToken(accessToken string) *oauth2.Token {
	return &oauth2.Token{
		AccessToken:  accessToken,
		RefreshToken: "refresh",
		Expiry:       time.Now().Add(time.Hour),
	}
}

func TestSetGCRAuth_CreatesPrivateFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions are not supported on Windows")
	}
	dir := filepath.Join(t.TempDir(), "gcloud")
	path := filepath.Join(dir, expectedFilename)

	if err := NewGCRCredStore(path).SetGCRAuth(testToken("access")); err != nil {
		t.Fatalf("SetGCRAuth: %v", err)
	}

	assertMode(t, dir, 0700)
	assertMode(t, path, 0600)
}

func TestSetGCRAuth_TightensExistingFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions are not supported on Windows")
	}
	path := filepath.Join(t.TempDir(), expectedFilename)
	if err := os.WriteFile(path, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}

	if err := NewGCRCredStore(path).SetGCRAuth(testToken("access")); err != nil {
		t.Fatalf("SetGCRAuth: %v", err)
	}

	assertMode(t, path, 0600)
}

func TestSetGCRAuth_OverwritesLongerContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), expectedFilename)
	s := NewGCRCredStore(path)
	if err := s.SetGCRAuth(testToken(strings.Repeat("a", 100))); err != nil {
		t.Fatalf("SetGCRAuth: %v", err)
	}
	if err := s.SetGCRAuth(testToken("short")); err != nil {
		t.Fatalf("SetGCRAuth: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	var creds dockerCredentials
	if err := json.Unmarshal(data, &creds); err != nil {
		t.Fatalf("credential file invalid after overwrite: %v\ncontents: %s", err, data)
	}
	if creds.GCRCreds == nil || creds.GCRCreds.AccessToken != "short" {
		t.Errorf("GCRCreds = %+v, want AccessToken %q", creds.GCRCreds, "short")
	}
}

func TestCreateCredentialFile_ReturnsErrorOnFailure(t *testing.T) {
	// Target path is an existing directory -> OpenFile fails.
	if f, err := (&credStore{credentialPath: t.TempDir()}).createCredentialFile(); err == nil {
		f.Close()
		t.Fatal("createCredentialFile() succeeded on a directory, want error")
	}

	// Parent path component is a regular file -> MkdirAll fails.
	parentFile := filepath.Join(t.TempDir(), "notadir")
	if err := os.WriteFile(parentFile, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if f, err := (&credStore{credentialPath: filepath.Join(parentFile, expectedFilename)}).createCredentialFile(); err == nil {
		f.Close()
		t.Fatal("createCredentialFile() succeeded under a regular file, want error")
	}
}
