package depgraph

import "sort"

// Component is one cycle: a strongly connected set of more than one node, or
// one node with a self-loop. Nodes are sorted, Arcs are the internal arcs.
type Component struct {
	Nodes []string `json:"nodes"`
	Arcs  []Arc    `json:"arcs"`
}

// SCCs is the cycle answer. Components are sorted by first member.
type SCCs struct {
	Components []Component `json:"components"`
	Complete   bool        `json:"complete"`
	Stoppers   []Stopper   `json:"stoppers"`
}

// StronglyConnected finds every cycle in g over the given arc kinds (empty =
// all) with an iterative Tarjan walk, so a deep chain cannot overflow the
// stack. Any node with a stop that is not Outward, and any unread node, could hide an arc
// to a tree node that closes a cycle, so each is a stopper and Complete means
// there are none. Outward stops hide arcs to nodes outside the
// tree, which are leaves, so they cannot close a cycle.
func StronglyConnected(g Digraph, kinds []string) (SCCs, error) {
	ks, err := validateKinds(kinds)
	if err != nil {
		return SCCs{}, err
	}
	ix, err := buildIndex(g, nil, ks)
	if err != nil {
		return SCCs{}, err
	}
	n := len(ix.ids)
	idx := make([]int, n)
	low := make([]int, n)
	on := make([]bool, n)
	for i := range idx {
		idx[i] = -1
	}
	type frame struct{ v, e int }
	var stack []int
	var call []frame
	counter := 0
	comp := make([]int, n)
	for i := range comp {
		comp[i] = -1
	}
	var groups [][]int
	for root := 0; root < n; root++ {
		if idx[root] >= 0 {
			continue
		}
		call = append(call, frame{root, 0})
		idx[root], low[root] = counter, counter
		counter++
		stack = append(stack, root)
		on[root] = true
		for len(call) > 0 {
			f := &call[len(call)-1]
			v := f.v
			if f.e < len(ix.out[v]) {
				w := ix.out[v][f.e].to
				f.e++
				if idx[w] < 0 {
					idx[w], low[w] = counter, counter
					counter++
					stack = append(stack, w)
					on[w] = true
					call = append(call, frame{w, 0})
				} else if on[w] && idx[w] < low[v] {
					low[v] = idx[w]
				}
				continue
			}
			if low[v] == idx[v] {
				var members []int
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					on[w] = false
					comp[w] = len(groups)
					members = append(members, w)
					if w == v {
						break
					}
				}
				sort.Ints(members)
				groups = append(groups, members)
			}
			call = call[:len(call)-1]
			if len(call) > 0 {
				p := call[len(call)-1].v
				if low[v] < low[p] {
					low[p] = low[v]
				}
			}
		}
	}
	res := SCCs{Components: []Component{}, Stoppers: []Stopper{}}
	for gi, members := range groups {
		arcs := []Arc{}
		self := false
		for _, v := range members {
			for _, a := range ix.out[v] {
				if comp[a.to] == gi {
					arcs = append(arcs, ix.arc(a))
					if a.to == v {
						self = true
					}
				}
			}
		}
		if len(members) < 2 && !self {
			continue
		}
		c := Component{Nodes: []string{}, Arcs: arcs}
		for _, v := range members {
			c.Nodes = append(c.Nodes, ix.ids[v])
		}
		res.Components = append(res.Components, c)
	}
	sort.Slice(res.Components, func(i, j int) bool {
		return res.Components[i].Nodes[0] < res.Components[j].Nodes[0]
	})
	for i := 0; i < n; i++ {
		if len(ix.inward[i]) > 0 {
			res.Stoppers = append(res.Stoppers, ix.stopperInward(i))
		}
	}
	res.Complete = len(res.Stoppers) == 0
	return res, nil
}
