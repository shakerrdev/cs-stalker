package live

func Parties(roster []string, teammates map[string][]string) map[string]int {
	index := make(map[string]int, len(roster))
	for i, id := range roster {
		index[id] = i
	}
	parent := make([]int, len(roster))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}

	for i, id := range roster {
		for _, mate := range teammates[id] {
			if j, ok := index[mate]; ok && j != i {
				a, b := find(i), find(j)
				if a != b {
					parent[max(a, b)] = min(a, b)
				}
			}
		}
	}

	sizes := make(map[int]int)
	for i := range roster {
		sizes[find(i)]++
	}
	numbers := make(map[int]int)
	parties := make(map[string]int)
	for i, id := range roster {
		root := find(i)
		if sizes[root] < 2 {
			continue
		}
		if _, ok := numbers[root]; !ok {
			numbers[root] = len(numbers) + 1
		}
		parties[id] = numbers[root]
	}
	return parties
}
