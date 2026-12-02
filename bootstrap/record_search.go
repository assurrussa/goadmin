package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"

	adminmiddleware "github.com/assurrussa/goadmin/infrastructure/core/middlewares"
	integrationroles "github.com/assurrussa/goadmin/internal/auth"
	"github.com/assurrussa/goadmin/internal/recordsearch"
)

// RecordSearchPath is owned by the core admin runtime.
const RecordSearchPath = "/auth/navigation/search"

const recordSearchCapability = "recordSearch"

type recordSearchPermissions interface {
	CheckCanonicalSubjectPermission(ctx context.Context, subject string, key integrationroles.PermissionKey) (bool, error)
}

func isRecordSearchRequest(c fiber.Ctx) bool {
	return c.Method() == fiber.MethodPost && c.Path() == RecordSearchPath
}

func recordSearchHandler(registry *recordsearch.Registry, permissions recordSearchPermissions) fiber.Handler {
	return func(c fiber.Ctx) error {
		c.Set(fiber.HeaderCacheControl, "no-store")
		admin := adminmiddleware.GetAdminAuth(c)
		if admin == nil || admin.ID <= 0 || admin.AuthSubjectID().IsZero() {
			return fiber.ErrUnauthorized
		}
		query, err := readRecordSearchQuery(c)
		if err != nil {
			return err
		}
		actor := recordsearch.Actor{AdminID: admin.ID, SubjectID: admin.AuthSubjectID().String()}
		authorize := func(ctx context.Context, key integrationroles.PermissionKey) (bool, error) {
			return permissions.CheckCanonicalSubjectPermission(ctx, actor.SubjectID, key)
		}
		return c.JSON(registry.Search(c.Context(), actor, query, authorize))
	}
}

func readRecordSearchQuery(c fiber.Ctx) (string, error) {
	const maxBodyBytes = 4 * 1024
	mediaType, _, err := mime.ParseMediaType(c.Get(fiber.HeaderContentType))
	if err != nil || mediaType != fiber.MIMEApplicationJSON {
		return "", fiber.ErrUnsupportedMediaType
	}
	if encoding := c.Get(fiber.HeaderContentEncoding); encoding != "" && !strings.EqualFold(encoding, "identity") {
		return "", fiber.ErrUnsupportedMediaType
	}
	raw := c.BodyRaw()
	if len(raw) > maxBodyBytes {
		return "", fiber.ErrRequestEntityTooLarge
	}
	if !utf8.Valid(raw) {
		return "", fiber.ErrBadRequest
	}
	var input struct {
		Query string `json:"query"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&input); err != nil {
		return "", fiber.ErrBadRequest
	}
	if err = decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return "", fiber.ErrBadRequest
	}
	query := strings.TrimSpace(input.Query)
	size := utf8.RuneCountInString(query)
	if size < 2 || size > 128 || strings.ContainsRune(query, '\x00') {
		return "", fiber.ErrBadRequest
	}
	return query, nil
}
