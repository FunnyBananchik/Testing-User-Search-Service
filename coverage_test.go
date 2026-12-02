package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var testXML = `<?xml version="1.0" encoding="UTF-8"?>
<dataset>
    <row>
        <id>3</id>
        <first_name>Charlie</first_name>
        <last_name>Brown</last_name>
        <age>20</age>
        <about>manager</about>
        <gender>male</gender>
    </row>
    <row>
        <id>1</id>
        <first_name>Alice</first_name>
        <last_name>Smith</last_name>
        <age>35</age>
        <about>engineer</about>
        <gender>female</gender>
    </row>
    <row>
        <id>2</id>
        <first_name>Bob</first_name>
        <last_name>Jones</last_name>
        <age>25</age>
        <about>designer</about>
        <gender>male</gender>
    </row>
</dataset>`

func setupTestDB(t *testing.T) {
	t.Helper()
	temp := t.TempDir()
	file := filepath.Join(temp, "test.xml")
	if err := os.WriteFile(file, []byte(testXML), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}
	oldDB := db
	db = file
	t.Cleanup(func() { db = oldDB })
}

func doRequest(t *testing.T, token, query string) (*httptest.ResponseRecorder, []User) {
	t.Helper()
	req := httptest.NewRequest("GET", "/"+query, nil)
	req.Header.Set("AccessToken", token)
	w := httptest.NewRecorder()
	SearchServer(w, req)
	var users []User
	if w.Code == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), &users); err != nil {
			t.Fatalf("cant unpack json: %v", err)
		}
	}
	return w, users
}

func TestSearchServerParsing(t *testing.T) {
	cases := []struct {
		Name      string
		Token     string
		Query     string
		Status    int
		ErrorName string
	}{
		{
			Name:   "empty token",
			Token:  "",
			Query:  "?limit=2&offset=1&query=on&order_field=Id&order_by=-1",
			Status: http.StatusUnauthorized,
		},
		{
			Name:   "invalid limit",
			Token:  "fgfdfgh",
			Query:  "?limit=fbh&offset=1&query=on&order_field=Id&order_by=-1",
			Status: http.StatusBadRequest,
		},
		{
			Name:   "invalid offset",
			Token:  "dsgdg",
			Query:  "?limit=3&offset=wqr&query=on&order_field=Id&order_by=-1",
			Status: http.StatusBadRequest,
		},
		{
			Name:      "bad order_field",
			Token:     "jfjfs",
			Query:     "?limit=3&offset=1&query=on&order_field=iucsw&order_by=-1",
			Status:    http.StatusBadRequest,
			ErrorName: ErrorBadOrderField,
		},
		{
			Name:   "empty order_field",
			Token:  "sghdh",
			Query:  "?limit=3&offset=1&query=on&order_field=&order_by=-1",
			Status: http.StatusOK,
		},
		{
			Name:   "invalid order_by",
			Token:  "dfggh",
			Query:  "?limit=3&offset=1&query=on&order_field=Id&order_by=wtqr",
			Status: http.StatusBadRequest,
		},
	}
	setupTestDB(t)
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			w, _ := doRequest(t, tc.Token, tc.Query)
			if w.Code != tc.Status {
				t.Errorf("wrong status: expected %d, got %d", tc.Status, w.Code)
			}
			if tc.ErrorName != "" {
				var errResp SearchErrorResponse
				err := json.Unmarshal(w.Body.Bytes(), &errResp)
				if err != nil {
					t.Fatalf("cant unpack error json: %v", err)
				}
				if errResp.Error != tc.ErrorName {
					t.Errorf("wrong error: expected %q, got %q", tc.ErrorName, errResp.Error)
				}
			}
		})
	}
}

func TestSearchServerReadingXML(t *testing.T) {
	temp := t.TempDir()
	brokenFile := filepath.Join(temp, "broken.xml")
	brokenXML := `<dataset><row><id>1</id></row`
	err := os.WriteFile(brokenFile, []byte(brokenXML), 0644)
	if err != nil {
		t.Fatalf("cant create broken file: %v", err)
	}
	cases := []struct {
		Name     string
		FileName string
		Status   int
	}{
		{
			Name:     "file not found",
			FileName: "1.xml",
			Status:   http.StatusInternalServerError,
		},
		{
			Name:     "broken file",
			FileName: brokenFile,
			Status:   http.StatusInternalServerError,
		},
		{
			Name:   "good file",
			Status: http.StatusOK,
		},
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			oldDb := db
			if tc.FileName != "" {
				db = tc.FileName
			}
			defer func() {
				db = oldDb
			}()
			w, _ := doRequest(t, "rdhhhj", "?limit=3&offset=1&query=on&order_field=Id&order_by=1")
			if w.Code != tc.Status {
				t.Errorf("expected status %d, got %d", tc.Status, w.Code)
			}
		})
	}
}
func TestSearchServerDo(t *testing.T) {
	setupTestDB(t)
	cases := []struct {
		Name  string
		Query string
		Users []User
	}{
		{
			Name:  "filter by name",
			Query: "?limit=100&offset=0&query=Alice&order_field=Id&order_by=1",
			Users: []User{
				{ID: 1, Name: "Alice Smith", Age: 35, About: "engineer", Gender: "female"},
			},
		},
		{
			Name:  "no matches (filtered)",
			Query: "?limit=100&offset=0&query=ehkukill&order_field=Id&order_by=1",
			Users: []User{},
		},
		{
			Name:  "empty filter",
			Query: "?limit=100&offset=0&query=&order_field=Id&order_by=1",
			Users: []User{
				{ID: 1, Name: "Alice Smith", Age: 35, About: "engineer", Gender: "female"},
				{ID: 2, Name: "Bob Jones", Age: 25, About: "designer", Gender: "male"},
				{ID: 3, Name: "Charlie Brown", Age: 20, About: "manager", Gender: "male"},
			},
		},
		{
			Name:  "sort by Name ask",
			Query: "?limit=100&offset=0&query=&order_field=Name&order_by=1",
			Users: []User{
				{ID: 1, Name: "Alice Smith", Age: 35, About: "engineer", Gender: "female"},
				{ID: 2, Name: "Bob Jones", Age: 25, About: "designer", Gender: "male"},
				{ID: 3, Name: "Charlie Brown", Age: 20, About: "manager", Gender: "male"},
			},
		},
		{
			Name:  "sort by Id desk",
			Query: "?limit=100&offset=0&query=&order_field=Id&order_by=-1",
			Users: []User{
				{ID: 3, Name: "Charlie Brown", Age: 20, About: "manager", Gender: "male"},
				{ID: 2, Name: "Bob Jones", Age: 25, About: "designer", Gender: "male"},
				{ID: 1, Name: "Alice Smith", Age: 35, About: "engineer", Gender: "female"},
			},
		},
		{
			Name:  "sort by Age ask",
			Query: "?limit=100&offset=0&query=&order_field=Age&order_by=1",
			Users: []User{
				{ID: 3, Name: "Charlie Brown", Age: 20, About: "manager", Gender: "male"},
				{ID: 2, Name: "Bob Jones", Age: 25, About: "designer", Gender: "male"},
				{ID: 1, Name: "Alice Smith", Age: 35, About: "engineer", Gender: "female"},
			},
		},
		{
			Name:  "no sort",
			Query: "?limit=100&offset=0&query=&order_field=Id&order_by=0",
			Users: []User{
				{ID: 3, Name: "Charlie Brown", Age: 20, About: "manager", Gender: "male"},
				{ID: 1, Name: "Alice Smith", Age: 35, About: "engineer", Gender: "female"},
				{ID: 2, Name: "Bob Jones", Age: 25, About: "designer", Gender: "male"},
			},
		},
		{
			Name:  "pagination first page",
			Query: "?limit=2&offset=0&query=&order_field=Id&order_by=1",
			Users: []User{
				{ID: 1, Name: "Alice Smith", Age: 35, About: "engineer", Gender: "female"},
				{ID: 2, Name: "Bob Jones", Age: 25, About: "designer", Gender: "male"},
			},
		},
		{
			Name:  "pagination second page",
			Query: "?limit=2&offset=2&query=&order_field=Id&order_by=1",
			Users: []User{
				{ID: 3, Name: "Charlie Brown", Age: 20, About: "manager", Gender: "male"},
			},
		},
		{
			Name:  "pagination out of range",
			Query: "?limit=2&offset=100&query=&order_field=Id&order_by=1",
			Users: []User{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			w, users := doRequest(t, "sgesegesg", tc.Query)
			if w.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", w.Code)
			}
			if !reflect.DeepEqual(tc.Users, users) {
				t.Errorf("wrong order:\nexpected: %v\ngot:      %v", tc.Users, users)
			}
		})
	}
}

//Тесты для клиента

func TestFindUsers(t *testing.T) {
	setupTestDB(t)
	temp := t.TempDir()
	brokenFile := filepath.Join(temp, "broken.xml")
	brokenXML := `<dataset><row><id>1</id></row`
	err := os.WriteFile(brokenFile, []byte(brokenXML), 0644)
	if err != nil {
		t.Fatalf("cant create broken file: %v", err)
	}
	ts := httptest.NewServer(http.HandlerFunc(SearchServer))
	defer ts.Close()
	cases := []struct {
		Name      string
		Token     string
		Req       SearchRequest
		Users     []User
		Db        string
		ErrorName string
	}{
		{
			Name:      "negative limit",
			Token:     "hftjkll",
			Req:       SearchRequest{Limit: -5, Offset: 0, Query: "Alice", OrderField: "Id", OrderBy: 1},
			ErrorName: "limit must be > 0",
		},
		{
			Name:      "negative offset",
			Token:     "hftjkll",
			Req:       SearchRequest{Limit: 2, Offset: -5, Query: "Alice", OrderField: "Id", OrderBy: 1},
			ErrorName: "offset must be > 0",
		},
		{
			Name:      "empty token",
			Token:     "",
			Req:       SearchRequest{Limit: 2, Offset: 1, Query: "Alice", OrderField: "Id", OrderBy: 1},
			ErrorName: "bad AccessToken",
		},
		{
			Name:      "server error",
			Token:     "hftjkll",
			Db:        brokenFile,
			Req:       SearchRequest{Limit: 2, Offset: 1, Query: "Alice", OrderField: "Id", OrderBy: 1},
			ErrorName: "SearchServer fatal error",
		},
		{
			Name:  "success, filter",
			Token: "hftjkll",
			Req:   SearchRequest{Limit: 26, Offset: 0, Query: "Alice", OrderField: "Id", OrderBy: 1},
			Users: []User{{ID: 1, Name: "Alice Smith", Age: 35, About: "engineer", Gender: "female"}},
		},
		{
			Name:  "success, sort by age desc",
			Token: "hftjkll",
			Req:   SearchRequest{Limit: 2, Offset: 0, Query: "", OrderField: "Age", OrderBy: -1},
			Users: []User{
				{ID: 1, Name: "Alice Smith", Age: 35, About: "engineer", Gender: "female"},
				{ID: 2, Name: "Bob Jones", Age: 25, About: "designer", Gender: "male"},
			},
		},
		{
			Name:      "ErrorBadOrderField",
			Token:     "hftjkll",
			Req:       SearchRequest{Limit: 2, Offset: 0, Query: "", OrderField: "eygs", OrderBy: -1},
			ErrorName: "OrderFeld eygs invalid",
		},
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			oldDb := db
			if tc.Db != "" {
				db = tc.Db
			}
			defer func() {
				db = oldDb
			}()
			client := &SearchClient{
				URL:         ts.URL,
				AccessToken: tc.Token,
			}
			resp, err := client.FindUsers(tc.Req)
			if tc.ErrorName != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.ErrorName)
				}
				if !strings.Contains(err.Error(), tc.ErrorName) {
					t.Errorf("expected error containing %q, got %q", tc.ErrorName, err.Error())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(tc.Users, resp.Users) {
				t.Errorf("wrong result:\nexpected: %#v\ngot:%#v", tc.Users, resp.Users)
			}
		})
	}
}

func TestFindUsersErrors(t *testing.T) {
	t.Run("timeout", func(t *testing.T) {
		slowServer := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(2 * time.Second)
			SearchServer(w, r)
		})
		ts := httptest.NewServer(slowServer)
		defer ts.Close()
		client := &SearchClient{URL: ts.URL, AccessToken: "cjfggj"}
		_, err := client.FindUsers(SearchRequest{Limit: 2, Offset: 0, Query: "", OrderField: "Age", OrderBy: -1})
		if err == nil || !strings.Contains(err.Error(), "timeout for") {
			t.Errorf("expected timeout error, got %v", err)
		}
	})
	t.Run("unknown error", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(SearchServer))
		ts.Close()
		client := &SearchClient{URL: ts.URL, AccessToken: "fjgjfj"}
		_, err := client.FindUsers(SearchRequest{Limit: 2, Offset: 0, Query: "", OrderField: "Age", OrderBy: -1})
		if err == nil || !strings.Contains(err.Error(), "unknown error") {
			t.Errorf("expected unknown error, got %v", err)
		}
	})
}
