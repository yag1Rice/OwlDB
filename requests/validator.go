package requests

// Validator is an interface for validating request data.
type validatorInterf interface {
	ValidateData(data []byte) error // ValidateData validates the given data and returns an error if validation fails.
}
