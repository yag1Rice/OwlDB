package storage

// Validator is an interface for validating document bodies on PATCH.
type validatorInterf interface {
	ValidateData(data []byte) error // ValidateData validates the given data and returns an error if validation fails.
}
