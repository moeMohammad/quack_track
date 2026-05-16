package profilemedia

type HTTPError struct {
	Status  int
	Message string
}

func NewHTTPError(status int, message string) HTTPError {
	return HTTPError{Status: status, Message: message}
}

func (e HTTPError) Error() string       { return e.Message }
func (e HTTPError) HTTPStatus() int     { return e.Status }
func (e HTTPError) HTTPMessage() string { return e.Message }
