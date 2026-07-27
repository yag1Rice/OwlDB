package requests

// dataStore is an interface for the registry that combines all datastore-related interfaces.
type dataStore interface {
	databaseManager   // DatabaseManager is responsible for managing databases.
	collectionQuerier // CollectionQuerier is responsible for querying collections.
	documentManager   // DocumentManager is responsible for managing documents.
	collectionManager // CollectionManager is responsible for managing collections.
}

// RequestHandler handles HTTP requests and interacts with the datastore,
// authenticator, validator, and the SSE event subscriber.
type RequestHandler struct {
	datastore       dataStore           // datastore is used to interact with the underlying data storage.
	auth            authenticatorInterf // auth is used to handle authentication and authorization.
	validator       validatorInterf     // validator is used to validate request data.
	eventSubscriber eventSubscriber     // eventSubscriber dispatches SSE updates to subscribers.
}

// NewRequestHandler constructs a RequestHandler with the provided datastore,
// authenticator, validator, and SSE event subscriber.
func NewRequestHandler(d dataStore, a authenticatorInterf, v validatorInterf, e eventSubscriber) RequestHandler {
	return RequestHandler{datastore: d, auth: a, validator: v, eventSubscriber: e}
}
