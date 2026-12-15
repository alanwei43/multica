package handler

import (
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/multica-ai/multica/server/internal/middleware"
	"github.com/multica-ai/multica/server/internal/taskssh"
)

type myTaskSSHKeyResponse struct {
	Status string              `json:"status"`
	Key    *myTaskSSHPublicKey `json:"key,omitempty"`
}

type myTaskSSHPublicKey struct {
	PublicKey   string    `json:"public_key"`
	Fingerprint string    `json:"fingerprint"`
	GeneratedAt time.Time `json:"generated_at"`
}

func requireLocalTaskSSHOwner(w http.ResponseWriter, r *http.Request) (string, bool) {
	if isMachineCredentialActor(r) || middleware.IsPersonalAccessToken(r.Context()) {
		writeError(w, http.StatusForbidden, "task SSH keys require a signed-in session")
		return "", false
	}
	userID, ok := requireUserID(w, r)
	if !ok {
		return "", false
	}
	owner := os.Getenv("MULTICA_TASK_SSH_OWNER_ID")
	if os.Getenv("MULTICA_TASK_SSH_LOCAL") != "1" || owner == "" || owner != userID || !parseUUID(owner).Valid {
		writeError(w, http.StatusNotFound, "local task SSH keys are not enabled for this account")
		return "", false
	}
	return userID, true
}

func (h *Handler) GetMyTaskSSHKey(w http.ResponseWriter, r *http.Request) {
	h.myTaskSSHKey(w, r, false)
}

func (h *Handler) GenerateMyTaskSSHKey(w http.ResponseWriter, r *http.Request) {
	h.myTaskSSHKey(w, r, true)
}

func (h *Handler) myTaskSSHKey(w http.ResponseWriter, r *http.Request, generate bool) {
	w.Header().Set("Cache-Control", "no-store")
	userID, ok := requireLocalTaskSSHOwner(w, r)
	if !ok {
		return
	}
	user, ok := h.loadLiveUser(w, r, userID)
	if !ok {
		return
	}
	username, err := taskssh.Username(user.Email)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "account email does not provide a supported SSH key directory name")
		return
	}
	store, err := taskssh.NewFromEnv()
	if errors.Is(err, taskssh.ErrNotFound) && !generate {
		writeJSON(w, http.StatusOK, myTaskSSHKeyResponse{Status: "missing"})
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "task SSH key store is unavailable")
		return
	}
	var key taskssh.PublicKey
	if generate {
		key, err = store.Ensure(r.Context(), userID, username)
	} else {
		key, err = store.Get(r.Context(), userID, username)
	}
	if errors.Is(err, taskssh.ErrNotFound) && !generate {
		writeJSON(w, http.StatusOK, myTaskSSHKeyResponse{Status: "missing"})
		return
	}
	if err != nil {
		writeError(w, http.StatusConflict, "task SSH key could not be loaded or generated; contact an administrator")
		return
	}
	writeJSON(w, http.StatusOK, myTaskSSHKeyResponse{
		Status: "ready",
		Key: &myTaskSSHPublicKey{
			PublicKey:   key.PublicKey,
			Fingerprint: key.Fingerprint,
			GeneratedAt: key.GeneratedAt,
		},
	})
}
