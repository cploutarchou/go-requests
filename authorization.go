package go_requests

import "encoding/base64"

// Authorization creates the value for the Authorization header:
//
//	auth := NewAuthorization().Basic("user", "password")
//	builder.Headers().Set("Authorization", auth.String())
type Authorization interface {
	// Bearer sets the authorization to bearer
	Bearer(token string) Authorization

	// Basic sets the authorization to basic
	Basic(username, password string) Authorization

	// String returns the value for the Authorization header. For basic it is encoded with base64. It has the password in
	// it, so don't log it.
	String() string

	// Type returns the type of the authorization
	Type() AuthorizationType

	// Value returns the token. For basic it returns "username:password"
	Value() string

	// IsBasic returns true if the authorization is basic
	IsBasic() bool

	// IsBearer returns true if the authorization is bearer
	IsBearer() bool

	// IsEmpty returns true if the authorization is empty
	IsEmpty() bool

	// IsSet returns true if the authorization is set
	IsSet() bool
}

// AuthorizationType is the type of the authorization header value
type AuthorizationType string

const (
	//AuthorizationTypeBasic is the basic authorization type
	AuthorizationTypeBasic AuthorizationType = "Basic"
	//AuthorizationTypeBearer is the bearer authorization type
	AuthorizationTypeBearer AuthorizationType = "Bearer"
)

// authorizationImpl is the implementation of the authorization interface
type authorizationImpl struct {
	authorizationType AuthorizationType
	value             string
}

// Bearer sets the authorization to bearer
func (a *authorizationImpl) Bearer(token string) Authorization {
	a.authorizationType = AuthorizationTypeBearer
	a.value = token
	return a
}

// Basic sets the authorization to basic
func (a *authorizationImpl) Basic(username, password string) Authorization {
	a.authorizationType = AuthorizationTypeBasic
	a.value = username + ":" + password
	return a
}

// String returns the value for the Authorization header. It is empty if the authorization is empty
func (a *authorizationImpl) String() string {
	if a.IsEmpty() {
		return ""
	}
	if a.IsBasic() {
		return string(AuthorizationTypeBasic) + " " + base64.StdEncoding.EncodeToString([]byte(a.value))
	}
	return string(a.authorizationType) + " " + a.value
}

// Type returns the type of the authorization
func (a *authorizationImpl) Type() AuthorizationType {
	return a.authorizationType
}

// Value returns the value of the authorization
func (a *authorizationImpl) Value() string {
	return a.value
}

// IsBasic returns true if the authorization is basic
func (a *authorizationImpl) IsBasic() bool {
	return a.authorizationType == AuthorizationTypeBasic
}

// IsBearer returns true if the authorization is bearer
func (a *authorizationImpl) IsBearer() bool {
	return a.authorizationType == AuthorizationTypeBearer
}

// IsEmpty returns true if the authorization is empty
func (a *authorizationImpl) IsEmpty() bool {
	return a.authorizationType == "" && a.value == ""
}

// IsSet returns true if the authorization is set
func (a *authorizationImpl) IsSet() bool {
	return !a.IsEmpty()
}

// NewAuthorization creates a new authorization
func NewAuthorization() Authorization {
	return &authorizationImpl{}
}
