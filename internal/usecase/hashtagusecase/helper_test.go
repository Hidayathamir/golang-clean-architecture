package hashtagusecase_test

import (
	"errors"
	"net/http"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
)

var assertAnError = errors.New("assert an error")

var notFound = errkit.SetCode(errors.New("record not found"), http.StatusNotFound)
