package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// TokenInfo contiene la información de un token JWT validado
type TokenInfo struct {
	JTI              string
	UserID           string    // cognito_user_id
	Email            string    // cognito_email
	Team             string    // Extraído del JWT
	Person           string    // Extraído del JWT
	IsRevoked        bool
	ExpiresAt        time.Time
	InferenceProfile string    // model_arn desde profiles
	ModelID          string    // ID del modelo
	ModelName        string    // Nombre del modelo
	ProfileName      string    // Nombre del perfil
	CognitoGroupName string    // Grupo de Cognito
}


// ValidateTokenAllowExpired valida un token JWT contra la base de datos
// permitiendo tokens expirados (para regeneración automática)
// NOTA: team y person deben extraerse de los claims del JWT, no de la BD
func (db *Database) ValidateTokenAllowExpired(ctx context.Context, tokenHash string) (*TokenInfo, error) {
	query := `
		SELECT 
			t.jti,
			t.cognito_user_id,
			t.cognito_email,
			t.is_revoked,
			t.expires_at,
			p.model_arn,
			p.profile_name,
			p.cognito_group_name,
			m.id,
			m.model_name
		FROM "identity-manager-tokens-tbl" t
		JOIN "identity-manager-profiles-tbl" p ON t.application_profile_id = p.id
		JOIN "identity-manager-models-tbl" m ON p.model_id = m.id
		WHERE t.token_hash = $1
			AND p.is_active = true
	`

	var info TokenInfo
	err := db.pool.QueryRow(ctx, query, tokenHash).Scan(
		&info.JTI,
		&info.UserID,
		&info.Email,
		&info.IsRevoked,
		&info.ExpiresAt,
		&info.InferenceProfile,
		&info.ProfileName,
		&info.CognitoGroupName,
		&info.ModelID,
		&info.ModelName,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("token not found or invalid")
		}
		return nil, fmt.Errorf("error validating token: %w", err)
	}

	// Update last_used_at timestamp (silent operation)
	updateQuery := `
		UPDATE "identity-manager-tokens-tbl"
		SET last_used_at = NOW()
		WHERE token_hash = $1
	`
	_, _ = db.pool.Exec(ctx, updateQuery, tokenHash)
	// Silently ignore errors - this is a non-critical operation

	// IMPORTANTE: Team y Person deben ser extraídos de los claims del JWT
	// por el middleware de autenticación, no de la base de datos
	return &info, nil
}

// MetricData contiene los datos de una métrica de request
type MetricData struct {
	UserID              string
	Team                string
	Person              string
	RequestTimestamp    time.Time
	ModelID             string
	RequestID           string
	SourceIP            string
	UserAgent           string
	AWSRegion           string
	TokensInput         int
	TokensOutput        int
	TokensCacheRead     int
	TokensCacheCreation int
	CostUSD             float64
	ProcessingTimeMS    int
	ResponseStatus      string
	ErrorMessage        string
}
