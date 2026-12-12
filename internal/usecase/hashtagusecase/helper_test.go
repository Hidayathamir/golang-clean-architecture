package hashtagusecase_test

import (
	"errors"
	"net/http"

	"github.com/Hidayathamir/golang-clean-architecture/pkg/errkit"
)

var assertAnError = errors.New("assert an error")

// The reason notFound is the shape a repository returns for an unknown row: the gorm is because
// "record not found" error tagged with 404 by the repository layer.
var notFound = errkit.SetCode(errors.New("record not found"), http.StatusNotFound)
