package library

// Notifier is told about a progress change after it is saved in the
// database. The TCP hub (package tcpsync) implements it and pushes the
// event to the user's other sessions. Defining it here keeps library free
// of any networking code and lets tests use a fake.
type Notifier interface {
	// PublishProgress sends e to every TCP session of userID except the one
	// whose id is exceptSession ("" means: send to all of them).
	PublishProgress(userID int64, exceptSession string, e Entry)
}
