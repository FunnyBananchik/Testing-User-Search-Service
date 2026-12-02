package main

import (
	"encoding/json"
	"encoding/xml"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
)

var db = "dataset.xml"

type xmlUser struct {
	ID     int    `xml:"id"`
	Name1  string `xml:"first_name"`
	Name2  string `xml:"last_name"`
	Age    int    `xml:"age"`
	About  string `xml:"about"`
	Gender string `xml:"gender"`
}
type xmlDataset struct {
	Rows []xmlUser `xml:"row"`
}

func SearchServer(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("AccessToken")
	if token == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	strLimit := r.URL.Query().Get("limit")
	limit, err := strconv.Atoi(strLimit)
	if err != nil {
		writeError(w, err.Error())
		return
	}
	strOffset := r.URL.Query().Get("offset")
	offset, err := strconv.Atoi(strOffset)
	if err != nil {
		writeError(w, err.Error())
		return
	}
	query := r.URL.Query().Get("query")
	orderField := r.URL.Query().Get("order_field")
	if orderField == "" {
		orderField = "Name"
	}
	if orderField != "Id" && orderField != "Name" && orderField != "Age" {
		writeError(w, ErrorBadOrderField)
		return
	}
	strOrderBy := r.URL.Query().Get("order_by")
	orderBy, err := strconv.Atoi(strOrderBy)
	if err != nil {
		writeError(w, err.Error())
		return
	}
	//чтение xml
	var dataset xmlDataset
	file, err := os.Open(db)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	defer file.Close()
	err = xml.NewDecoder(file).Decode(&dataset)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	var users []User
	for _, val := range dataset.Rows {
		users = append(users, User{
			ID:     val.ID,
			Name:   val.Name1 + " " + val.Name2,
			Age:    val.Age,
			About:  val.About,
			Gender: val.Gender,
		})
	}
	//фильтрация
	var usersFiltred []User
	if query == "" {
		usersFiltred = users
	} else {
		for _, val := range users {
			if strings.Contains(val.Name, query) || strings.Contains(val.About, query) {
				usersFiltred = append(usersFiltred, val)
			}
		}
	}
	//сортировка
	switch {
	case orderBy == 1:
		sort.Slice(usersFiltred, func(i, j int) bool {
			return comp(usersFiltred[i], usersFiltred[j], orderField)
		})
	case orderBy == -1:
		sort.Slice(usersFiltred, func(i, j int) bool {
			return comp(usersFiltred[j], usersFiltred[i], orderField)
		})
	}
	//пагинация
	if offset >= len(usersFiltred) {
		usersFiltred = []User{}
	} else {
		usersFiltred = usersFiltred[offset:]
	}
	if limit < len(usersFiltred) {
		usersFiltred = usersFiltred[:limit]
	}
	data, err := json.Marshal(usersFiltred)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func comp(a, b User, field string) bool {
	switch field {
	case "Id":
		return a.ID < b.ID
	case "Name":
		return a.Name < b.Name
	case "Age":
		return a.Age < b.Age
	}
	return false
}
func writeError(w http.ResponseWriter, msg string) {
	data, err := json.Marshal(SearchErrorResponse{msg})
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	w.Write(data)
}
