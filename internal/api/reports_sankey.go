package api

import (
	"sort"

	"cashcache/internal/domain"
)

func buildSankeyFlow(
	incByCat map[string]int64,
	expByCat map[string]int64,
	expByCatName map[string]string,
	expByCatColor map[string]string,
	expByCatGroup map[string]string,
	curIncome, curExpense int64,
) domain.SankeyFlow {
	nodes := make([]domain.SankeyNode, 0)
	links := make([]domain.SankeyLink, 0)
	added := make(map[string]bool)
	addNode := func(name, kind, color string) {
		if !added[name] {
			added[name] = true
			nodes = append(nodes, domain.SankeyNode{Name: name, Kind: kind, Color: color})
		}
	}

	if curIncome == 0 && curExpense == 0 {
		return domain.SankeyFlow{Nodes: nodes, Links: links}
	}

	const hubName = "Total Cash Flow"
	addNode(hubName, "hub", "#38bdf8")

	// Income sources -> Hub (suffix to prevent collisions with expense categories)
	type pair struct {
		name  string
		cents int64
	}
	incList := make([]pair, 0, len(incByCat))
	for k, v := range incByCat {
		if v > 0 {
			incList = append(incList, pair{k, v})
		}
	}
	sort.Slice(incList, func(i, j int) bool { return incList[i].cents > incList[j].cents })
	var otherInc int64
	for i, p := range incList {
		if i < 6 {
			label := p.name + " (In)"
			addNode(label, "income", "#10b981")
			links = append(links, domain.SankeyLink{Source: label, Target: hubName, ValueCents: p.cents})
		} else {
			otherInc += p.cents
		}
	}
	if otherInc > 0 {
		addNode("Other Income (In)", "income", "#10b981")
		links = append(links, domain.SankeyLink{Source: "Other Income (In)", Target: hubName, ValueCents: otherInc})
	}

	// Deficit inflow if expenses exceed income
	if curExpense > curIncome {
		addNode("Savings Drawdown", "deficit", "#f59e0b")
		links = append(links, domain.SankeyLink{Source: "Savings Drawdown", Target: hubName, ValueCents: curExpense - curIncome})
	}

	// Hub -> Net Savings
	if curIncome > curExpense {
		addNode("Net Savings", "savings", "#10b981")
		links = append(links, domain.SankeyLink{Source: hubName, Target: "Net Savings", ValueCents: curIncome - curExpense})
	}

	// Hub -> Expense Groups -> Individual Categories
	type expItem struct {
		name  string
		group string
		color string
		cents int64
	}
	expList := make([]expItem, 0, len(expByCat))
	for cid, v := range expByCat {
		if v > 0 {
			expList = append(expList, expItem{
				name:  expByCatName[cid],
				group: expByCatGroup[cid],
				color: expByCatColor[cid],
				cents: v,
			})
		}
	}
	sort.Slice(expList, func(i, j int) bool { return expList[i].cents > expList[j].cents })

	groupTotals := make(map[string]int64)
	catByGroup := make(map[string][]expItem)
	var otherSmall int64
	minThreshold := curExpense / 50 // 2%
	for i, it := range expList {
		if i < 10 && it.cents >= minThreshold {
			grpLabel := it.group + " (Grp)"
			groupTotals[grpLabel] += it.cents
			catByGroup[grpLabel] = append(catByGroup[grpLabel], it)
		} else {
			otherSmall += it.cents
		}
	}
	for grpLabel, tot := range groupTotals {
		addNode(grpLabel, "group", "#64748b")
		links = append(links, domain.SankeyLink{Source: hubName, Target: grpLabel, ValueCents: tot})
		for _, it := range catByGroup[grpLabel] {
			catLabel := it.name
			// Guarantee strict layer separation from income/group nodes
			if added[catLabel] && catLabel != grpLabel {
				catLabel = it.name + " (Out)"
			}
			if catLabel == grpLabel {
				catLabel = it.name + " (Cat)"
			}
			addNode(catLabel, "category", it.color)
			links = append(links, domain.SankeyLink{Source: grpLabel, Target: catLabel, ValueCents: it.cents})
		}
	}
	if otherSmall > 0 {
		addNode("Other Expenses", "category", "#64748b")
		links = append(links, domain.SankeyLink{Source: hubName, Target: "Other Expenses", ValueCents: otherSmall})
	}
	return domain.SankeyFlow{Nodes: nodes, Links: links}
}
