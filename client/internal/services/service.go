// Package services implements the client's workflows and keeps CKKS secrets local.
package services

import (
	"tugas4-ckks-store/client/internal/remote"
	"tugas4-ckks-store/client/internal/storage"
	"tugas4-ckks-store/crypto"
)

func New(accounts *storage.Store, upstream *remote.Client, profiles crypto.ProfilesFile, cryptography crypto.ClientCrypto) *Service {
	return &Service{accounts: accounts, upstream: upstream, profiles: profiles, crypto: cryptography}
}

func fail(kind ProblemKind, message string) *Problem {
	return &Problem{Kind: kind, Message: message}
}

func fromRemote(problem *remote.Problem) *Problem {
	if problem == nil {
		return nil
	}
	kind := Internal
	switch problem.Kind {
	case remote.BadRequest:
		kind = InvalidInput
	case remote.NotFound:
		kind = NotFound
	case remote.Conflict:
		kind = Conflict
	case remote.Unavailable:
		kind = StoreUnavailable
	case remote.BadGateway:
		kind = StoreFailure
	}
	return &Problem{Kind: kind, Message: problem.Message, Uncertain: problem.Uncertain}
}

func unreadableWrite() *Problem {
	return &Problem{
		Kind:      StoreFailure,
		Message:   "The store accepted the request, but the client could not read its result. Check the balance or history before retrying.",
		Uncertain: true,
	}
}
