schema "main" {}

table "categories" {
  schema        = schema.main
  without_rowid = true
  column "id" {
    type = blob
  }
  column "name" {
    type = text
  }
  primary_key {
    columns = [column.id]
  }
  check "id_length" {
    expr = "typeof(id) = 'blob' AND length(id) = 16"
  }
  index "categories_name" {
    unique  = true
    columns = [column.name]
  }
}

table "equipment" {
  schema        = schema.main
  without_rowid = true
  column "id" {
    type = blob
  }
  column "asset_tag" {
    type = text
  }
  column "name" {
    type = text
  }
  column "category_id" {
    type = blob
  }
  column "condition" {
    type    = text
    default = "SERVICEABLE"
  }
  primary_key {
    columns = [column.id]
  }
  check "id_length" {
    expr = "typeof(id) = 'blob' AND length(id) = 16"
  }
  foreign_key "equipment_category" {
    columns     = [column.category_id]
    ref_columns = [table.categories.column.id]
  }
  check "equipment_condition" {
    expr = "condition IN ('SERVICEABLE', 'UNDER_MAINTENANCE')"
  }
  index "equipment_asset_tag" {
    unique  = true
    columns = [column.asset_tag]
  }
  index "equipment_name" {
    columns = [column.name, column.id]
  }
  index "equipment_category_id" {
    columns = [column.category_id]
  }
}

table "members" {
  schema        = schema.main
  without_rowid = true
  column "id" {
    type = blob
  }
  column "name" {
    type = text
  }
  column "status" {
    type    = text
    default = "ACTIVE"
  }
  primary_key {
    columns = [column.id]
  }
  check "id_length" {
    expr = "typeof(id) = 'blob' AND length(id) = 16"
  }
  check "member_status" {
    expr = "status IN ('ACTIVE', 'SUSPENDED')"
  }
  index "members_name" {
    columns = [column.name, column.id]
  }
}

# All instants are Unix microseconds. A NULL returned_at denotes an active loan.
table "loans" {
  schema        = schema.main
  without_rowid = true
  column "id" {
    type = blob
  }
  column "equipment_id" {
    type = blob
  }
  column "member_id" {
    type = blob
  }
  column "checked_out_at" {
    type = integer
  }
  column "due_at" {
    type = integer
  }
  column "returned_at" {
    type = integer
    null = true
  }
  primary_key {
    columns = [column.id]
  }
  check "id_length" {
    expr = "typeof(id) = 'blob' AND length(id) = 16"
  }
  foreign_key "loan_equipment" {
    columns     = [column.equipment_id]
    ref_columns = [table.equipment.column.id]
  }
  foreign_key "loan_member" {
    columns     = [column.member_id]
    ref_columns = [table.members.column.id]
  }
  check "loan_due" {
    expr = "due_at > checked_out_at"
  }
  check "loan_return" {
    expr = "returned_at >= checked_out_at"
  }
  index "one_active_loan_per_item" {
    unique  = true
    columns = [column.equipment_id]
    where   = "returned_at IS NULL"
  }
  index "active_loans_by_member" {
    columns = [column.member_id]
    where   = "returned_at IS NULL"
  }
  index "active_loans_by_due_date" {
    columns = [column.due_at]
    where   = "returned_at IS NULL"
  }
  index "loans_by_checkout" {
    columns = [column.checked_out_at, column.id]
  }
  index "equipment_history" {
    columns = [column.equipment_id, column.checked_out_at, column.id]
  }
  index "member_history" {
    columns = [column.member_id, column.checked_out_at, column.id]
  }
}

table "lending_activity" {
  schema        = schema.main
  without_rowid = true
  column "id" {
    type = blob
  }
  column "loan_id" {
    type = blob
  }
  column "kind" {
    type = text
  }
  column "occurred_at" {
    type = integer
  }
  column "due_at" {
    type = integer
  }
  primary_key {
    columns = [column.id]
  }
  check "id_length" {
    expr = "typeof(id) = 'blob' AND length(id) = 16"
  }
  foreign_key "activity_loan" {
    columns     = [column.loan_id]
    ref_columns = [table.loans.column.id]
  }
  check "activity_kind" {
    expr = "kind IN ('CHECKED_OUT', 'EXTENDED', 'RETURNED')"
  }
  index "recent_activity" {
    columns = [column.occurred_at, column.id]
  }
  index "activity_loan_id" {
    columns = [column.loan_id]
  }
}
