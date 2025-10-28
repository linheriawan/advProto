package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// Authenticator handles JWT validation
type Authenticator struct {
	jwtSecret      []byte
	devModeNoAuth  bool
}

// Claims represents the JWT claims
type Claims struct {
	UserID  string   `json:"userId"`
	Email   string   `json:"email"`
	Roles   []string `json:"roles"`
	jwt.RegisteredClaims
}

// NewAuthenticator creates a new authenticator
func NewAuthenticator(secret string, devModeNoAuth bool) *Authenticator {
	return &Authenticator{
		jwtSecret:     []byte(secret),
		devModeNoAuth: devModeNoAuth,
	}
}

// ValidateToken validates a JWT token and returns claims
func (a *Authenticator) ValidateToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		// Validate signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return a.jwtSecret, nil
	})

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid {
		return claims, nil
	}

	return nil, errors.New("invalid token")
}

// UnaryInterceptor is a gRPC unary interceptor for authentication
func UnaryInterceptor(authenticator *Authenticator) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req interface{},
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (interface{}, error) {
		// Skip auth for health check and reflection (for development/testing)
		if strings.HasSuffix(info.FullMethod, "/Health/Check") ||
			strings.Contains(info.FullMethod, "grpc.reflection") {
			return handler(ctx, req)
		}

		// Skip auth if dev mode enabled (for testing with grpcurl)
		if authenticator.devModeNoAuth {
			return handler(ctx, req)
		}

		// Extract token from metadata
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return nil, errors.New("missing metadata")
		}

		authHeader := md.Get("authorization")
		if len(authHeader) == 0 {
			return nil, errors.New("missing authorization header")
		}

		// Extract Bearer token
		token := strings.TrimPrefix(authHeader[0], "Bearer ")
		claims, err := authenticator.ValidateToken(token)
		if err != nil {
			return nil, fmt.Errorf("invalid token: %v", err)
		}

		// Add claims to context
		ctx = context.WithValue(ctx, "claims", claims)
		return handler(ctx, req)
	}
}

// StreamInterceptor is a gRPC stream interceptor for authentication
func StreamInterceptor(authenticator *Authenticator) grpc.StreamServerInterceptor {
	return func(
		srv interface{},
		ss grpc.ServerStream,
		info *grpc.StreamServerInfo,
		handler grpc.StreamHandler,
	) error {
		// Skip auth for health check
		if strings.HasSuffix(info.FullMethod, "/Health/Watch") {
			return handler(srv, ss)
		}

		// Skip auth if dev mode enabled (for testing with grpcurl)
		if authenticator.devModeNoAuth {
			return handler(srv, ss)
		}

		// Extract token from metadata
		md, ok := metadata.FromIncomingContext(ss.Context())
		if !ok {
			return errors.New("missing metadata")
		}

		authHeader := md.Get("authorization")
		if len(authHeader) == 0 {
			return errors.New("missing authorization header")
		}

		// Extract Bearer token
		token := strings.TrimPrefix(authHeader[0], "Bearer ")
		_, err := authenticator.ValidateToken(token)
		if err != nil {
			return fmt.Errorf("invalid token: %v", err)
		}

		return handler(srv, ss)
	}
}

// GetClaimsFromContext extracts claims from context
func GetClaimsFromContext(ctx context.Context) (*Claims, error) {
	claims, ok := ctx.Value("claims").(*Claims)
	if !ok {
		return nil, errors.New("no claims in context")
	}
	return claims, nil
}
