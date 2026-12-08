package store

// Unavailable stands in for the data folder when there is none: it keeps
// nothing and says why, so commands that do not need one still work.
type Unavailable struct{ Err error }

func (u Unavailable) SaveList(string, []byte) error   { return u.Err }
func (u Unavailable) LoadList(string) ([]byte, error) { return nil, u.Err }

// ListNames names no lists, so listing works without a data folder.
func (u Unavailable) ListNames() ([]string, error) { return nil, nil }

func (u Unavailable) ListPath(string) string               { return "" }
func (u Unavailable) SaveListCheck(string, []byte) error   { return u.Err }
func (u Unavailable) LoadListCheck(string) ([]byte, error) { return nil, u.Err }
func (u Unavailable) SaveCheck(string, []byte) error       { return u.Err }
func (u Unavailable) LoadCheck(string) ([]byte, error)     { return nil, u.Err }
