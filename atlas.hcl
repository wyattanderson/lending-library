variable "database" {
  type    = string
  default = getenv("LENDING_LIBRARY_DATABASE__PATH") != "" ? getenv("LENDING_LIBRARY_DATABASE__PATH") : "lending-library.db"
}

env "local" {
  src = "file://internal/store/schema.hcl"
  dev = "sqlite://file?mode=memory&_fk=1"
  url = "sqlite://${var.database}?_fk=1"
  migration {
    dir = "file://internal/store/migrations"
  }
}
