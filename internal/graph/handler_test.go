package graph

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/wyattanderson/lending-library/internal/store"
)

type queryLog struct {
	*sql.DB
	mu    sync.Mutex
	calls map[string]int
}

func (q *queryLog) record(query string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.calls[strings.Fields(query)[2]]++
}

func (q *queryLog) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	q.record(query)
	return q.DB.QueryContext(ctx, query, args...)
}

func (q *queryLog) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	q.record(query)
	return q.DB.QueryRowContext(ctx, query, args...)
}

func workshop(t *testing.T) (http.Handler, *queryLog) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "workshop.db")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	tp := noop.NewTracerProvider()
	db, err := store.Open(path, tp)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	files, err := filepath.Glob("../store/migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		migration, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), string(migration))
		require.NoError(t, err)
	}
	_, err = db.ExecContext(t.Context(), `
 INSERT INTO categories VALUES(1,'Power'),(2,'Hand');
 INSERT INTO members(id,name) VALUES(1,'Pat'),(2,'Pat'),(3,'Sam');
 INSERT INTO equipment(id,asset_tag,name,category_id) VALUES
 (1,'EQ-1','Drill',1),(2,'EQ-2','Drill',1),(3,'EQ-3','Saw',2);
 `)
	require.NoError(t, err)
	log := &queryLog{DB: db, calls: map[string]int{}}
	s := store.NewStore(db)
	s.Queries = store.New(log)
	return NewHandler(s, tp, PersistedQueries{}), log
}

func request(t *testing.T, query string) *http.Request {
	t.Helper()
	body, err := json.Marshal(map[string]string{"query": query})
	require.NoError(t, err)
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/graphql",
		bytes.NewReader(body),
	)
	req.Header.Set("Content-Type", "application/json")
	return req
}

func execute(t *testing.T, h http.Handler, query string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, request(t, query))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return rec.Body.String()
}

func TestMemberSearch(t *testing.T) {
	h, db := workshop(t)
	_, err := db.ExecContext(t.Context(), `
 UPDATE members SET status='SUSPENDED' WHERE id=2;
 INSERT INTO loans VALUES(1,1,1,1,2,NULL);`)
	require.NoError(t, err)
	got := execute(t, h, `{
 loanLimit
 matches:members(search:"aT"){totalCount edges{node{id status activeLoanCount}}}
 byID:members(search:"member-3"){totalCount edges{node{name}}}
 none:members(search:"%"){totalCount edges{node{id}}}
 }`)
	assert.JSONEq(t, `{"data":{
 "loanLimit":5,
 "matches":{"totalCount":2,"edges":[
 {"node":{"id":"member-1","status":"ACTIVE","activeLoanCount":1}},
 {"node":{"id":"member-2","status":"SUSPENDED","activeLoanCount":0}}]},
 "byID":{"totalCount":1,"edges":[{"node":{"name":"Sam"}}]},
 "none":{"totalCount":0,"edges":[]}
 }}`, got)
}

func TestReturnForMaintenance(t *testing.T) {
	h, db := workshop(t)
	_, err := db.ExecContext(t.Context(), `INSERT INTO loans VALUES(1,1,1,1,2,NULL)`)
	require.NoError(t, err)
	got := execute(t, h, `mutation {
 returnLoan(loanId:"loan-1",condition:UNDER_MAINTENANCE){
 ...on LoanChange{loan{status equipment{condition availability currentLoan{id}} borrower{activeLoanCount}}
 overview{activeLoanCount equipmentUnderMaintenanceCount}}
 }}`)
	assert.JSONEq(t, `{"data":{"returnLoan":{
 "loan":{"status":"RETURNED","equipment":{"condition":"UNDER_MAINTENANCE","availability":"UNDER_MAINTENANCE","currentLoan":null},"borrower":{"activeLoanCount":0}},
 "overview":{"activeLoanCount":0,"equipmentUnderMaintenanceCount":1}
 }}}`, got)
}

func TestNestedReads(t *testing.T) {
	// Advance the batch window only after all sibling resolvers have run.
	synctest.Test(t, testNestedReads)
}

func testNestedReads(t *testing.T) {
	h, log := workshop(t)
	_, err := log.ExecContext(t.Context(), `
 INSERT INTO loans VALUES(1,1,2,1,4,3),(2,1,1,5,6,NULL),(3,3,1,5,7,NULL);
 `)
	require.NoError(t, err)
	got := execute(t, h, `{equipment {edges {node {
 id availability category {name} currentLoan {borrower {name activeLoanCount} equipment {id}}
 }}}}`)
	assert.JSONEq(t, `{"data":{"equipment":{"edges":[
 {"node":{"id":"equipment-1","availability":"ON_LOAN","category":{"name":"Power"},"currentLoan":{"borrower":{"name":"Pat","activeLoanCount":2},"equipment":{"id":"equipment-1"}}}},
 {"node":{"id":"equipment-2","availability":"AVAILABLE","category":{"name":"Power"},"currentLoan":null}},
 {"node":{"id":"equipment-3","availability":"ON_LOAN","category":{"name":"Hand"},"currentLoan":{"borrower":{"name":"Pat","activeLoanCount":2},"equipment":{"id":"equipment-3"}}}}
 ]}}}`, got)
	assert.Equal(
		t,
		map[string]int{
			"ListEquipment":               1,
			"CategoriesByIDs":             1,
			"CurrentLoansByEquipmentIDs":  1,
			"MembersByIDs":                1,
			"ActiveLoanCountsByMemberIDs": 1,
		},
		log.calls,
	)

	got = execute(t, h, `{
 members {edges {node {id activeLoans(first:1){totalCount edges{node{id}}}
 loanHistory(first:1){totalCount edges{node{id}} pageInfo{hasNextPage}}}}}
 loans(filter:OVERDUE){totalCount edges {node{id isOverdue}}}
 overview {overdueLoanCount}
 }`)
	assert.JSONEq(t, `{"data":{
 "members":{"edges":[
 {"node":{"id":"member-1","activeLoans":{"totalCount":2,"edges":[{"node":{"id":"loan-3"}}]},"loanHistory":{"totalCount":2,"edges":[{"node":{"id":"loan-3"}}],"pageInfo":{"hasNextPage":true}}}},
 {"node":{"id":"member-2","activeLoans":{"totalCount":0,"edges":[]},"loanHistory":{"totalCount":1,"edges":[{"node":{"id":"loan-1"}}],"pageInfo":{"hasNextPage":false}}}},
 {"node":{"id":"member-3","activeLoans":{"totalCount":0,"edges":[]},"loanHistory":{"totalCount":0,"edges":[],"pageInfo":{"hasNextPage":false}}}}
 ]},"loans":{"totalCount":2,"edges":[{"node":{"id":"loan-3","isOverdue":true}},{"node":{"id":"loan-2","isOverdue":true}}]},
 "overview":{"overdueLoanCount":2}}}`, got)
	for _, name := range []string{"ActiveLoansByMemberIDs", "HistoryByMemberIDs", "LoanCountsByMemberIDs"} {
		assert.Equal(t, 1, log.calls[name], name)
	}

	got = execute(t, h, fmt.Sprintf(`{
 member(id:"member-1"){activeLoans(after:%q){totalCount edges{node{id}}}}
 equipmentItem(id:"equipment-1"){loanHistory(after:%q){totalCount edges{node{id isOverdue}}}}
 }`, cursor("loan", 3, "5"), cursor("loan", 2, "5")))
	assert.JSONEq(
		t,
		`{"data":{"member":{"activeLoans":{"totalCount":2,"edges":[{"node":{"id":"loan-2"}}]}},
 "equipmentItem":{"loanHistory":{"totalCount":2,"edges":[{"node":{"id":"loan-1","isOverdue":false}}]}}}}`,
		got,
	)
}

func TestFilteredCursorAndNode(t *testing.T) {
	h, _ := workshop(t)
	got := execute(
		t,
		h,
		`{equipment(search:"drILL",categoryId:"category-1",availability:AVAILABLE,first:1){
 totalCount pageInfo{hasNextPage startCursor endCursor} edges{node{id} cursor}}}`,
	)
	c := cursor("equipment", 1, "Drill")
	assert.JSONEq(
		t,
		fmt.Sprintf(
			`{"data":{"equipment":{"totalCount":2,"pageInfo":{"hasNextPage":true,"startCursor":%[1]q,"endCursor":%[1]q},"edges":[{"node":{"id":"equipment-1"},"cursor":%[1]q}]}}}`,
			c,
		),
		got,
	)
	got = execute(
		t,
		h,
		`mutation{updateEquipment(input:{equipmentId:"equipment-1",name:null,condition:UNDER_MAINTENANCE,categoryId:"category-2"}){
 ...on EquipmentChange{equipment{name availability category{id}} overview{equipmentUnderMaintenanceCount}}}}`,
	)
	assert.JSONEq(
		t,
		`{"data":{"updateEquipment":{"equipment":{"name":"Drill","availability":"UNDER_MAINTENANCE","category":{"id":"category-2"}},"overview":{"equipmentUnderMaintenanceCount":1}}}}`,
		got,
	)
	got = execute(t, h, fmt.Sprintf(`{
 equipment(search:"drILL",categoryId:"category-1",availability:AVAILABLE,first:1,after:%q){
 totalCount pageInfo{hasNextPage hasPreviousPage} edges{node{id}}}
 a:node(id:"equipment-1"){__typename ...on Equipment{availability}}
 b:node(id:"category-1"){__typename}
 c:node(id:"member-1"){__typename}
 d:node(id:"workshop"){__typename}
 e:node(id:"member-999"){id}
 f:member(id:"equipment-1"){id}
 }`, c))
	assert.JSONEq(
		t,
		`{"data":{"equipment":{"totalCount":1,"pageInfo":{"hasNextPage":false,"hasPreviousPage":true},"edges":[{"node":{"id":"equipment-2"}}]},
 "a":{"__typename":"Equipment","availability":"UNDER_MAINTENANCE"},"b":{"__typename":"Category"},"c":{"__typename":"Member"},"d":{"__typename":"WorkshopOverview"},"e":null,"f":null}}`,
		got,
	)
}

func TestLoanMutations(t *testing.T) {
	h, _ := workshop(t)
	got := execute(t, h, `mutation{
 checkout:checkOutEquipment(input:{equipmentId:"equipment-1",memberId:"member-1",dueAt:"2099-01-01T00:00:00Z"}){
 ...on LoanChange{loan{id equipment{availability} borrower{activeLoanCount}} overview{activeLoanCount}}}
 race:checkOutEquipment(input:{equipmentId:"equipment-1",memberId:"member-2",dueAt:"2099-01-01T00:00:00Z"}){
 __typename ...on EquipmentOnLoanError{equipment{currentLoan{borrower{id}}}}}
 edit:updateEquipment(input:{equipmentId:"equipment-1",condition:UNDER_MAINTENANCE}){__typename}
 extendLoan(input:{loanId:"loan-1",dueAt:"2099-02-01T00:00:00Z"}){...on LoanChange{activity{kind dueAt}}}
 returnLoan(loanId:"loan-1"){...on LoanChange{loan{status equipment{availability currentLoan{id}} borrower{activeLoanCount}} overview{activeLoanCount}}}
 again:returnLoan(loanId:"loan-1"){__typename ...on LoanAlreadyReturnedError{loan{status}}}
 }`)
	assert.JSONEq(t, `{"data":{
 "checkout":{"loan":{"id":"loan-1","equipment":{"availability":"ON_LOAN"},"borrower":{"activeLoanCount":1}},"overview":{"activeLoanCount":1}},
 "race":{"__typename":"EquipmentOnLoanError","equipment":{"currentLoan":{"borrower":{"id":"member-1"}}}},
 "edit":{"__typename":"EquipmentOnLoanError"},
 "extendLoan":{"activity":{"kind":"EXTENDED","dueAt":"2099-02-01T00:00:00Z"}},
 "returnLoan":{"loan":{"status":"RETURNED","equipment":{"availability":"AVAILABLE","currentLoan":null},"borrower":{"activeLoanCount":0}},"overview":{"activeLoanCount":0}},
 "again":{"__typename":"LoanAlreadyReturnedError","loan":{"status":"RETURNED"}}}}`, got)
	got = execute(t, h, `{
 node(id:"event-1"){...on LendingActivity{dueAt loan{dueAt status}}}
 overview{recentActivity(limit:2){kind loan{id}}}
 loan(id:"loan-1"){status}
 }`)
	assert.JSONEq(
		t,
		`{"data":{"node":{"dueAt":"2099-01-01T00:00:00Z","loan":{"dueAt":"2099-02-01T00:00:00Z","status":"RETURNED"}},
 "overview":{"recentActivity":[{"kind":"RETURNED","loan":{"id":"loan-1"}},{"kind":"EXTENDED","loan":{"id":"loan-1"}}]},"loan":{"status":"RETURNED"}}}`,
		got,
	)
}

func TestRejectionsAndFieldErrors(t *testing.T) {
	h, _ := workshop(t)
	got := execute(t, h, `mutation{
 setMemberStatus(memberId:"member-1",status:SUSPENDED){...on MemberChange{member{status}}}
 suspended:checkOutEquipment(input:{equipmentId:"equipment-1",memberId:"member-1",dueAt:"2099-01-01T00:00:00Z"}){__typename}
 invalid:checkOutEquipment(input:{equipmentId:"equipment-1",memberId:"member-2",dueAt:"2000-01-01T00:00:00Z"}){__typename}
 missing:checkOutEquipment(input:{equipmentId:"equipment-1",memberId:"member-99",dueAt:"2099-01-01T00:00:00Z"}){...on NotFoundError{requestedId}}
 updateEquipment(input:{equipmentId:"equipment-1",categoryId:"category-99"}){...on NotFoundError{requestedId}}
 }`)
	assert.JSONEq(
		t,
		`{"data":{"setMemberStatus":{"member":{"status":"SUSPENDED"}},"suspended":{"__typename":"MemberSuspendedError"},
 "invalid":{"__typename":"InvalidDueDateError"},"missing":{"requestedId":"member-99"},"updateEquipment":{"requestedId":"category-99"}}}`,
		got,
	)
	got = execute(
		t,
		h,
		`{member(id:"member-1"){name activeLoans(first:0){edges{cursor}} loanHistory(after:"bad"){totalCount}}}`,
	)
	assert.JSONEq(
		t,
		`{"errors":[{"message":"invalid cursor","locations":[{"line":1,"column":65}],"path":["member","loanHistory"]}],"data":{"member":{"name":"Pat","activeLoans":{"edges":[]},"loanHistory":null}}}`,
		got,
	)
}

func TestInvalidOperation(t *testing.T) {
	h, _ := workshop(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, request(t, "{ unknownField }"))
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "unknownField")
	got := execute(t, h, "subscription {workshopChanged {__typename}}")
	assert.Contains(t, got, "subscriptions require an event stream")
}

func TestSubscription(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _ := workshop(t)
		req := request(t, `subscription{workshopChanged{__typename
 ...on LoanChange{loan{status borrower{activeLoanCount}}}
 ...on LoanBecameOverdue{loan{isOverdue} overview{overdueLoanCount}}
 }}`)
		ctx, cancel := context.WithCancel(req.Context())
		defer cancel()
		req.Header.Set("Accept", "text/event-stream")
		rec := httptest.NewRecorder()
		go h.ServeHTTP(rec, req.WithContext(ctx))
		synctest.Wait()

		got := execute(
			t,
			h,
			`mutation {checkOutEquipment(input:{equipmentId:"equipment-1",memberId:"member-1",dueAt:"2000-01-01T01:00:00Z"}){__typename}}`,
		)
		require.JSONEq(t, `{"data":{"checkOutEquipment":{"__typename":"LoanChange"}}}`, got)
		time.Sleep(2 * time.Hour)
		got = execute(t, h, `mutation {returnLoan(loanId:"loan-1"){__typename}}`)
		require.JSONEq(t, `{"data":{"returnLoan":{"__typename":"LoanChange"}}}`, got)
		time.Sleep(time.Second)
		cancel()
		synctest.Wait()
		assert.Equal(t, "text/event-stream", rec.Header().Get("Content-Type"))
		var events []string
		for line := range strings.SplitSeq(rec.Body.String(), "\n") {
			if data, ok := strings.CutPrefix(line, "data: "); ok {
				events = append(events, data)
			}
		}
		require.Len(t, events, 3, rec.Body.String())
		assert.JSONEq(
			t,
			`{"data":{"workshopChanged":{"__typename":"LoanChange","loan":{"status":"ACTIVE","borrower":{"activeLoanCount":1}}}}}`,
			events[0],
		)
		assert.JSONEq(
			t,
			`{"data":{"workshopChanged":{"__typename":"LoanBecameOverdue","loan":{"isOverdue":true},"overview":{"overdueLoanCount":1}}}}`,
			events[1],
		)
		assert.JSONEq(
			t,
			`{"data":{"workshopChanged":{"__typename":"LoanChange","loan":{"status":"RETURNED","borrower":{"activeLoanCount":0}}}}}`,
			events[2],
		)
	})
}

func TestRepeatedReads(t *testing.T) {
	h, log := workshop(t)
	_, err := log.ExecContext(t.Context(), `INSERT INTO loans VALUES(1,1,1,1,2,NULL)`)
	require.NoError(t, err)
	got := execute(t, h, `{
  overview {id}
  summary: node(id:"workshop") {...on WorkshopOverview{loanCount}}
  loan(id:"loan-1") {
   equipment {currentLoan {id}}
   borrower {activeLoanCount activeLoans {totalCount}}
  }
  copy:node(id:"loan-1"){id}
 }`)
	assert.JSONEq(t, `{"data":{
 "overview":{"id":"workshop"},"summary":{"loanCount":1},
 "loan":{"equipment":{"currentLoan":{"id":"loan-1"}},"borrower":{"activeLoanCount":1,"activeLoans":{"totalCount":1}}},
 "copy":{"id":"loan-1"}}}`, got)
	assert.Equal(
		t,
		map[string]int{
			"GetOverview":                 1,
			"LoansByIDs":                  1,
			"MembersByIDs":                1,
			"EquipmentByIDs":              1,
			"ActiveLoanCountsByMemberIDs": 1,
		},
		log.calls,
	)
}
