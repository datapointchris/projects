package model

import "strconv"

// ItemHandle is what an item is shown by: its number, or the tail of its id
// where it has none, which a database once kept as a copy of an API may hold.
func ItemHandle(number *int, id string) string {
	if number != nil {
		return strconv.Itoa(*number)
	}
	return ShortID(id)
}

// ItemReference is what an item is named by where a person types it back: its
// number, or its whole id where it has none, because the tail ItemHandle shows
// resolves to nothing.
func ItemReference(number *int, id string) string {
	if number != nil {
		return strconv.Itoa(*number)
	}
	return id
}

// ShortID is the last eight characters of an id, the handle of anything with no
// number. A UUIDv7 front-loads its millisecond timestamp, so a prefix is
// identical for everything created in the same ~65s window. The entropy is in
// the tail.
func ShortID(id string) string {
	if len(id) > 8 {
		return id[len(id)-8:]
	}
	return id
}
