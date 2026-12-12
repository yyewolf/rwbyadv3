package utils

import (
	"errors"

	"github.com/labstack/echo/v5"
	"github.com/yyewolf/rwbyadv3/internal/models"
)

func GetRedirectForW(w string) (redirectUri string, err error) {
	switch w {
	case "main":
		redirectUri = "/"
	default:
		return "", errors.New("invalid redirect")
	}

	return redirectUri, nil
}

func GetSessionFromContext(c *echo.Context) *models.Cookie {
	return c.Get("session").(*models.Cookie)
}
