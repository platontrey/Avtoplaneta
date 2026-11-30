package squirrel

type UpdateBuilder struct{}

func Update(string) UpdateBuilder { return UpdateBuilder{} }

func (b UpdateBuilder) Set(column string, value interface{}) UpdateBuilder { return b }

func (b UpdateBuilder) SetMap(clauses map[string]interface{}) UpdateBuilder { return b }
