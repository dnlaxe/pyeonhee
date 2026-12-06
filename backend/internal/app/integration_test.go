//go:build integration

package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"

	"github.com/dnlaxe/pyeonhee/backend/internal/app"
	"github.com/dnlaxe/pyeonhee/backend/internal/store"
)

func TestListListingsAgainstDynamoDB(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping live DynamoDB check in short mode")
	}
	tableName := os.Getenv("TABLE_NAME")
	if tableName == "" {
		t.Skip("TABLE_NAME not set; skipping live DynamoDB check")
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.New(store.Config{DB: dynamodb.NewFromConfig(awsCfg), Table: tableName})
	if err != nil {
		t.Fatal(err)
	}
	a, err := app.New(app.Config{Store: st})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/listings", nil)
	rec := httptest.NewRecorder()
	a.NewRouter().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
	}
	var resp app.ListingsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("expected JSON listings object, got %q: %v", rec.Body.String(), err)
	}
	if resp.Jobs == nil || resp.Market == nil || resp.Services == nil {
		t.Fatalf("expected non-nil listing slices, got %+v", resp)
	}
}
