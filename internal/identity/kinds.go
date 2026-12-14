package identity

// CategoryKind marks equipment categories.
type CategoryKind struct{}

// Prefix identifies the category namespace.
func (CategoryKind) Prefix() string { return "cat" }

// CategoryID identifies a category shared by equipment items.
type CategoryID = ID[CategoryKind]

// EquipmentKind marks individual inventory items.
type EquipmentKind struct{}

// Prefix identifies the equipment namespace.
func (EquipmentKind) Prefix() string { return "eqp" }

// EquipmentID identifies one physical item independently of its asset tag.
type EquipmentID = ID[EquipmentKind]

// MemberKind marks workshop members.
type MemberKind struct{}

// Prefix identifies the member namespace.
func (MemberKind) Prefix() string { return "mem" }

// MemberID identifies a member across their borrowing history.
type MemberID = ID[MemberKind]

// LoanKind marks loans.
type LoanKind struct{}

// Prefix identifies the loan namespace.
func (LoanKind) Prefix() string { return "lon" }

// LoanID identifies a loan from checkout through return.
type LoanID = ID[LoanKind]

// LendingActivityKind marks events in a loan's history.
type LendingActivityKind struct{}

// Prefix identifies the lending activity namespace.
func (LendingActivityKind) Prefix() string { return "act" }

// LendingActivityID identifies a single checkout, extension, or return.
type LendingActivityID = ID[LendingActivityKind]

// WorkshopOverviewKind identifies the synthetic workshop singleton.
type WorkshopOverviewKind struct{}

// Prefix identifies the workshop overview namespace.
func (WorkshopOverviewKind) Prefix() string { return "ovw" }
