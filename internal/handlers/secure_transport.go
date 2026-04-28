package handlers

import (
	"net/http"
	"souvenir-claim-app/internal/config"
	"souvenir-claim-app/internal/securetransport"
)

func SecureTransportConfigHandler(cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		publicConfig := securetransport.Public()
		
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"enabled":              publicConfig.Enabled,
				"algorithm":            publicConfig.Algorithm,
				"key_id":               publicConfig.KeyID,
				"public_key":           publicConfig.PublicKey,
				"allowPlaintextSubmit": cfg.Security.AllowPlaintextSubmit,
			},
		})
	}
}
