-- Create "categories" table
CREATE TABLE "categories" (
  "id" blob NOT NULL,
  "name" text NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "id_length" CHECK (typeof(id) = 'blob' AND length(id) = 16)
) WITHOUT ROWID;
-- Create index "categories_name" to table: "categories"
CREATE UNIQUE INDEX "categories_name" ON "categories" ("name");
-- Create "equipment" table
CREATE TABLE "equipment" (
  "id" blob NOT NULL,
  "asset_tag" text NOT NULL,
  "name" text NOT NULL,
  "category_id" blob NOT NULL,
  "condition" text NOT NULL DEFAULT 'SERVICEABLE',
  PRIMARY KEY ("id"),
  CONSTRAINT "equipment_category" FOREIGN KEY ("category_id") REFERENCES "categories" ("id"),
  CONSTRAINT "id_length" CHECK (typeof(id) = 'blob' AND length(id) = 16),
  CONSTRAINT "equipment_condition" CHECK (condition IN ('SERVICEABLE', 'UNDER_MAINTENANCE'))
) WITHOUT ROWID;
-- Create index "equipment_asset_tag" to table: "equipment"
CREATE UNIQUE INDEX "equipment_asset_tag" ON "equipment" ("asset_tag");
-- Create index "equipment_name" to table: "equipment"
CREATE INDEX "equipment_name" ON "equipment" ("name", "id");
-- Create index "equipment_category_id" to table: "equipment"
CREATE INDEX "equipment_category_id" ON "equipment" ("category_id");
-- Create "members" table
CREATE TABLE "members" (
  "id" blob NOT NULL,
  "name" text NOT NULL,
  "status" text NOT NULL DEFAULT 'ACTIVE',
  PRIMARY KEY ("id"),
  CONSTRAINT "id_length" CHECK (typeof(id) = 'blob' AND length(id) = 16),
  CONSTRAINT "member_status" CHECK (status IN ('ACTIVE', 'SUSPENDED'))
) WITHOUT ROWID;
-- Create index "members_name" to table: "members"
CREATE INDEX "members_name" ON "members" ("name", "id");
-- Create "loans" table
CREATE TABLE "loans" (
  "id" blob NOT NULL,
  "equipment_id" blob NOT NULL,
  "member_id" blob NOT NULL,
  "checked_out_at" integer NOT NULL,
  "due_at" integer NOT NULL,
  "returned_at" integer,
  PRIMARY KEY ("id"),
  CONSTRAINT "loan_equipment" FOREIGN KEY ("equipment_id") REFERENCES "equipment" ("id"),
  CONSTRAINT "loan_member" FOREIGN KEY ("member_id") REFERENCES "members" ("id"),
  CONSTRAINT "id_length" CHECK (typeof(id) = 'blob' AND length(id) = 16),
  CONSTRAINT "loan_due" CHECK (due_at > checked_out_at),
  CONSTRAINT "loan_return" CHECK (returned_at >= checked_out_at)
) WITHOUT ROWID;
-- Create index "one_active_loan_per_item" to table: "loans"
CREATE UNIQUE INDEX "one_active_loan_per_item" ON "loans" ("equipment_id") WHERE returned_at IS NULL;
-- Create index "active_loans_by_member" to table: "loans"
CREATE INDEX "active_loans_by_member" ON "loans" ("member_id") WHERE returned_at IS NULL;
-- Create index "active_loans_by_due_date" to table: "loans"
CREATE INDEX "active_loans_by_due_date" ON "loans" ("due_at") WHERE returned_at IS NULL;
-- Create index "loans_by_checkout" to table: "loans"
CREATE INDEX "loans_by_checkout" ON "loans" ("checked_out_at", "id");
-- Create index "equipment_history" to table: "loans"
CREATE INDEX "equipment_history" ON "loans" ("equipment_id", "checked_out_at", "id");
-- Create index "member_history" to table: "loans"
CREATE INDEX "member_history" ON "loans" ("member_id", "checked_out_at", "id");
-- Create "lending_activity" table
CREATE TABLE "lending_activity" (
  "id" blob NOT NULL,
  "loan_id" blob NOT NULL,
  "kind" text NOT NULL,
  "occurred_at" integer NOT NULL,
  "due_at" integer NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "activity_loan" FOREIGN KEY ("loan_id") REFERENCES "loans" ("id"),
  CONSTRAINT "id_length" CHECK (typeof(id) = 'blob' AND length(id) = 16),
  CONSTRAINT "activity_kind" CHECK (kind IN ('CHECKED_OUT', 'EXTENDED', 'RETURNED'))
) WITHOUT ROWID;
-- Create index "recent_activity" to table: "lending_activity"
CREATE INDEX "recent_activity" ON "lending_activity" ("occurred_at", "id");
-- Create index "activity_loan_id" to table: "lending_activity"
CREATE INDEX "activity_loan_id" ON "lending_activity" ("loan_id");
