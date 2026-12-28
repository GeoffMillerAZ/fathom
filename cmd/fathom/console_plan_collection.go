package main

import (
	"net/url"

	"github.com/geoffmilleraz/fathom/internal/console"
	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/ui/collectionview"
)

// Plan rows and repository lines are separate record types. The proof ledger
// uses this declaration for its list of remaining rows.
var planRowCollection = collection.MustNew(collection.Config[console.PlanRowView]{
	Name: "plan-rows", One: "row", Many: "rows", Prefix: "row.",
	ID:    func(r console.PlanRowView) string { return r.ID },
	Title: func(r console.PlanRowView) string { return r.Title },
	Fields: []collection.Field[console.PlanRowView]{
		collection.Category("state", "State", func(r console.PlanRowView) string { return r.State },
			collection.Choice{Value: console.RowOpen},
			collection.Choice{Value: console.RowInProgress, Tone: collection.ToneAccent},
			collection.Choice{Value: console.RowClaimedFailing, Tone: collection.ToneDanger},
			collection.Choice{Value: console.RowClaimedUnknown, Tone: collection.ToneCaution},
			collection.Choice{Value: console.RowMeasuredStale, Tone: collection.ToneCaution},
			collection.Choice{Value: console.RowOpWaiting, Tone: collection.ToneCaution}),
		collection.Text("contract", "Contract", func(r console.PlanRowView) string { return r.Contract }),
	},
	Views: []collection.View{collection.ViewTable, collection.ViewBoard},
	Default: collection.Query{
		View: collection.ViewTable, Size: collection.AllRows, Sort: []collection.Sort{},
	},
})

func renderRemainingCollection(rows []console.PlanRowView, path string, values url.Values) string {
	q, _ := planRowCollection.Schema().ParseQuery(values)
	hrefs := make(map[string]string, len(rows))
	for _, row := range rows {
		hrefs[row.ID] = row.Href
	}
	return collectionview.Render(planRowCollection.Apply(rows, q), collectionview.Options{
		Path: path,
		Href: func(row collection.Row) string { return hrefs[row.ID] },
	})
}
