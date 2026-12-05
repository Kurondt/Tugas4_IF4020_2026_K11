package services

import (
	"context"
	"errors"
	"os"
	"sort"

	"tugas4-ckks-store/client/internal/remote"
	"tugas4-ckks-store/client/internal/storage"
	"tugas4-ckks-store/crypto"
)

func (c *Service) account(id string) (storage.Account, *Problem) {
	if !storage.ValidUserID(id) {
		return storage.Account{}, fail(InvalidInput, "Enter a valid account ID.")
	}
	saved, err := c.accounts.Get(id)
	if errors.Is(err, os.ErrNotExist) {
		return storage.Account{}, fail(NotFound, "Activate an account or import its keys on this device first.")
	}
	if err != nil {
		return storage.Account{}, fail(Internal, "The client could not read the saved account.")
	}
	return saved, nil
}

func profileSlots(profile crypto.ProfileConfig) (int, error) {
	params, err := crypto.BuildCKKSParameters(profile)
	if err != nil {
		return 0, err
	}
	return params.MaxSlots(), nil
}

func (c *Service) Profiles() (ProfilesResult, *Problem) {
	profiles := make([]ProfileInfo, 0, len(c.profiles.Profiles))
	for name, profile := range c.profiles.Profiles {
		slots, err := profileSlots(profile)
		if err != nil {
			return ProfilesResult{}, fail(Internal, "The client could not load the CKKS profiles.")
		}
		profiles = append(profiles, ProfileInfo{Name: name, Slots: slots})
	}
	sort.Slice(profiles, func(i, j int) bool { return profiles[i].Name < profiles[j].Name })
	return ProfilesResult{DefaultProfile: c.profiles.DefaultProfile, Profiles: profiles}, nil
}

func (c *Service) Accounts() ([]AccountInfo, *Problem) {
	accounts, err := c.accounts.List()
	if err != nil {
		return nil, fail(Internal, "The client could not read the saved accounts.")
	}
	info := make([]AccountInfo, len(accounts))
	for i, account := range accounts {
		info[i] = AccountInfo(account)
	}
	return info, nil
}

func (c *Service) createPendingAccount(id, profileName string, profile crypto.ProfileConfig) (storage.Account, *Problem) {
	slots, err := profileSlots(profile)
	if err != nil {
		return storage.Account{}, fail(Internal, "The client could not load this profile.")
	}
	keys, err := c.crypto.GenerateKeys(profile)
	if err != nil {
		return storage.Account{}, fail(Internal, "The client could not generate the account keys.")
	}
	initial, err := c.crypto.EncryptScalar(keys.ParamsB64, keys.PublicB64, 0)
	if err != nil {
		return storage.Account{}, fail(Internal, "The client could not encrypt the initial balance.")
	}
	saved := storage.Account{
		AccountInfo:    storage.AccountInfo{UserID: id, Profile: profileName, Slots: slots, PendingActivation: true},
		Keys:           keys,
		InitialBalance: initial,
	}
	if err := c.accounts.Save(saved); err != nil {
		return storage.Account{}, fail(Internal, "The client could not save the account keys.")
	}
	return saved, nil
}

func (c *Service) Activate(ctx context.Context, userID, profileName string) (AccountBalance, *Problem) {
	if !storage.ValidUserID(userID) {
		return AccountBalance{}, fail(InvalidInput, "Enter an account ID of up to 128 bytes without slashes or surrounding spaces.")
	}
	if profileName == "" {
		profileName = c.profiles.DefaultProfile
	}
	profile, err := c.profiles.ProfileByName(profileName)
	if err != nil {
		return AccountBalance{}, fail(InvalidInput, "Choose a supported CKKS profile.")
	}
	unlock := c.accounts.Lock(userID)
	defer unlock()
	saved, err := c.accounts.Get(userID)
	canMarkRejected := errors.Is(err, os.ErrNotExist) || saved.ActivationRejected
	switch {
	case errors.Is(err, os.ErrNotExist):
		var problem *Problem
		saved, problem = c.createPendingAccount(userID, profileName, profile)
		if problem != nil {
			return AccountBalance{}, problem
		}
	case err != nil:
		return AccountBalance{}, fail(Internal, "The client could not read the saved account.")
	case !saved.PendingActivation || saved.Profile != profileName:
		return AccountBalance{}, fail(Conflict, "This account already has saved keys. Select it from the list of local accounts.")
	}
	// Record the attempt before contacting the store so a crash leaves the keys protected.
	if saved.ActivationRejected {
		saved.ActivationRejected = false
		if err := c.accounts.Save(saved); err != nil {
			return AccountBalance{}, fail(Internal, "The client could not save the activation attempt.")
		}
	}
	request := remote.ActivateRequest{
		UserID:            saved.UserID,
		ParamsB64:         saved.Keys.ParamsB64,
		PublicKeyB64:      saved.Keys.PublicB64,
		RelinKeyB64:       saved.Keys.RelinB64,
		InitialBalanceB64: saved.InitialBalance,
	}
	response, upstreamProblem := c.upstream.Activate(ctx, request)
	if problem := fromRemote(upstreamProblem); problem != nil {
		if canMarkRejected && !problem.Uncertain {
			saved.ActivationRejected = true
			if err := c.accounts.Save(saved); err != nil {
				return AccountBalance{}, fail(Internal, "The client could not save the rejected activation status.")
			}
		}
		return AccountBalance{}, problem
	}
	balance, err := c.decryptAmount(saved, response.BalanceB64)
	if err != nil || response.UserID != saved.UserID || !amountMatches(balance.Value, 0) {
		return AccountBalance{}, unreadableWrite()
	}
	saved.MarkActivated()
	if err := c.accounts.Save(saved); err != nil {
		return AccountBalance{}, &Problem{
			Kind:      Internal,
			Message:   "The store activated the account and the keys are saved. Check the balance to confirm the local status.",
			Uncertain: true,
		}
	}
	return AccountBalance{Account: AccountInfo(saved.AccountInfo), Balance: balance}, nil
}

func (c *Service) ImportBackup(data []byte) (AccountInfo, *Problem) {
	manifest, keys, err := storage.DecodeBackup(data)
	if err != nil {
		return AccountInfo{}, fail(InvalidInput, "Choose a valid CKKS Store backup archive.")
	}
	profile, err := c.profiles.ProfileByName(manifest.Profile)
	if err != nil || manifest.Profile == "" {
		return AccountInfo{}, fail(InvalidInput, "The backup uses an unsupported CKKS profile.")
	}
	if err := crypto.ValidateKeyBundle(profile, keys); err != nil {
		return AccountInfo{}, fail(InvalidInput, "The backup keys do not match each other or their CKKS profile.")
	}
	if manifest.InitialBalance != "" {
		initial, err := c.crypto.DecryptScalar(keys.ParamsB64, keys.SecretB64, manifest.InitialBalance)
		if err != nil || !amountMatches(initial, 0) {
			return AccountInfo{}, fail(InvalidInput, "The backup contains an invalid pending activation.")
		}
	}
	slots, err := profileSlots(profile)
	if err != nil {
		return AccountInfo{}, fail(Internal, "The client could not load this profile.")
	}
	unlock := c.accounts.Lock(manifest.UserID)
	defer unlock()
	saved, err := c.accounts.Get(manifest.UserID)
	if err == nil {
		if saved.Keys == keys && saved.Profile == manifest.Profile {
			return AccountInfo(saved.AccountInfo), nil
		}
		if !saved.ActivationRejected || manifest.InitialBalance != "" {
			return AccountInfo{}, fail(Conflict, "Different keys are already saved for this account.")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return AccountInfo{}, fail(Internal, "The client could not read the saved account.")
	}
	saved = storage.Account{
		AccountInfo: storage.AccountInfo{
			UserID:            manifest.UserID,
			Profile:           manifest.Profile,
			Slots:             slots,
			PendingActivation: manifest.InitialBalance != "",
		},
		Keys:           keys,
		InitialBalance: manifest.InitialBalance,
	}
	if err := c.accounts.Save(saved); err != nil {
		return AccountInfo{}, fail(Internal, "The client could not save the imported keys.")
	}
	return AccountInfo(saved.AccountInfo), nil
}

func (c *Service) ExportBackup(id string) ([]byte, *Problem) {
	saved, problem := c.account(id)
	if problem != nil {
		return nil, problem
	}
	data, err := storage.EncodeBackup(saved)
	if err != nil {
		return nil, fail(Internal, "The client could not create the backup archive.")
	}
	return data, nil
}
