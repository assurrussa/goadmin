package main

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/assurrussa/goadmin/features/crud"
	"github.com/assurrussa/goadmin/host"
)

func TestProductImageUploadPolicy(t *testing.T) {
	file := host.File{ObjectType: productImageObject}
	dedicated := host.UploadContext{Metadata: map[string]string{"context": productImageObject}}
	for _, action := range []string{"upload", "resume"} {
		if err := (productImageUpload{}).authorizeObject(t.Context(), dedicated, action, file); !errors.Is(err, crud.ErrDenied) {
			t.Fatalf("%s with product images disabled = %v", action, err)
		}
		enabled := productImageUpload{enabled: true}
		if err := enabled.authorizeObject(t.Context(), host.UploadContext{}, action, file); !errors.Is(err, crud.ErrDenied) {
			t.Fatalf("%s without dedicated context = %v", action, err)
		}
		if err := enabled.authorizeObject(t.Context(), dedicated, action, file); err != nil {
			t.Fatalf("%s with dedicated context = %v", action, err)
		}
		if err := (productImageUpload{}).authorizeObject(t.Context(), host.UploadContext{}, action, host.File{ObjectType: "admin"}); err != nil {
			t.Fatalf("ordinary %s = %v", action, err)
		}
	}
}

func TestNormalizeDraftEdit(t *testing.T) {
	for _, test := range []struct {
		name, input, want string
	}{
		{"name only", `{"name":"New title","revision":"9","product_id":"12"}`, `{"product_id":"12","revision":"9","name":"New title"}`},
		{"clears description", `{"product_id":"12","revision":"9","description":""}`, `{"product_id":"12","revision":"9","description":""}`},
		{"requires an edit", `{"product_id":"12","revision":"9"}`, ""},
		{"requires a revision", `{"product_id":"12","name":"New title"}`, ""},
		{"rejects noncanonical id", `{"product_id":"012","revision":"9","name":"New title"}`, ""},
		{"rejects null", `{"product_id":"12","revision":"9","description":null}`, ""},
		{"rejects blank name", `{"product_id":"12","revision":"9","name":"  "}`, ""},
		{"rejects control NUL", `{"product_id":"12","revision":"9","description":"abc\u0000"}`, ""},
		{"rejects extra fields", `{"product_id":"12","revision":"9","name":"New title","stock":0}`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			var input map[string]json.RawMessage
			if err := json.Unmarshal([]byte(test.input), &input); err != nil {
				t.Fatal(err)
			}
			result, err := normalizeDraftEdit("1", input)
			if test.want == "" {
				if !errors.Is(err, crud.ErrInvalidQuery) {
					t.Fatalf("normalizeDraftEdit = %s, %v; want invalid input", result, err)
				}
				return
			}
			if err != nil || string(result) != test.want {
				t.Fatalf("normalizeDraftEdit = %s, %v; want %s", result, err, test.want)
			}
		})
	}
}
