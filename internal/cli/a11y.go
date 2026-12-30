package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/xlsft/zinc/internal/audit"
)

var severity = map[string]int{"minor": 1, "moderate": 2, "serious": 3, "critical": 4}

func fails(a audit.Accessibility, threshold string) bool {
	for _, v := range a.Violations {
		if threshold != "" && severity[v.Impact] >= severity[threshold] {
			return true
		}
	}
	return false
}

func printAccessibility(a audit.Accessibility) {
	fmt.Printf("Accessibility  %d rules passed · %d violated · %d need review\n", a.Passed, len(a.Violations), len(a.Incomplete))
	for _, v := range a.Violations {
		fmt.Printf("\n[%s] %s · %s\n", safeText(v.Impact), safeText(v.ID), safeText(v.Help))
		for _, n := range v.Nodes {
			fmt.Printf("  %s  %s\n", safeText(fmt.Sprint(n.Target)), safeText(strings.Join(strings.Fields(n.Failure), " ")))
		}
		fmt.Println(" ", safeText(v.HelpURL))
	}
	for _, v := range a.Incomplete {
		fmt.Printf("Review  %s · %s\n", safeText(v.ID), safeText(v.Help))
	}
}

func a11yCLI(target string, args []string) (int, error) {
	var o options
	f := flags("a11y", &o)
	threshold := f.String("fail-on", "", "Choose minor, moderate, serious or critical")
	scope := f.String("selector", "", "Limit checks to matching elements")
	if target == "" {
		return showFlags(f)
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	if *threshold != "" && severity[*threshold] == 0 {
		return 1, fmt.Errorf("unknown impact %q", *threshold)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	a, err := o.Accessibility(ctx, browsers(), target, *scope)
	if err != nil {
		return 1, err
	}
	if o.json || o.output != "" {
		if err = outputJSON(o.output, a); err != nil {
			return 1, err
		}
	} else {
		printAccessibility(a)
	}
	if fails(a, *threshold) {
		return 2, nil
	}
	return 0, nil
}
