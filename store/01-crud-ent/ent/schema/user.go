package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// User 描述資料表長什麼樣子。沒寫 id，ent 預設會加一個自動遞增的整數主鍵
type User struct {
	ent.Schema
}

func (User) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "ent_users"}}
}

func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("name").MaxLen(64).Unique(),
	}
}