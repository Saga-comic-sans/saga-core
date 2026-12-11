package store

import (
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/identity"
	"github.com/hikiuzrx/saga/internal/node/domain/patients"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
)

// Store must keep satisfying every domain interface it implements.
var (
	_ domain.TxRunner = (*Store)(nil)
	_ domain.Auditor  = (*Store)(nil)
	_ identity.Repo   = (*Store)(nil)
	_ platform.Repo   = (*Store)(nil)
	_ patients.Repo   = (*Store)(nil)
	_ patients.Blobs  = Files{}
)
