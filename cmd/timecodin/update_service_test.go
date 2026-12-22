package main

import "testing"

func TestServiceFrom(t *testing.T) {
	for _, c := range []struct {
		argv, env []string
		addr, db  string
	}{
		{[]string{"/usr/bin/timecodin", "serve", "-addr", "127.0.0.1:9", "-db=/d/x.db", ""}, nil, "127.0.0.1:9", "/d/x.db"},
		{[]string{"/usr/bin/timecodin", "serve", "--db", "/d/x.db"}, []string{"TIMECODIN_ADDR=:7", "TIMECODIN_DB=/other"}, ":7", "/d/x.db"},
		{[]string{"/usr/bin/timecodin", "serve"}, []string{"HOME=/home/t"}, "127.0.0.1:8080", "/home/t/.timecodin/timecodin.db"},
		{[]string{"/usr/bin/timecodin", "serve"}, []string{"TIMECODIN_DB=postgres://h/d"}, "127.0.0.1:8080", "postgres://h/d"},
	} {
		s, err := serviceFrom("timecodin", c.argv, c.env)
		if err != nil {
			t.Fatal(err)
		}
		if s.addr != c.addr || s.db != c.db {
			t.Errorf("%v: %s %s", c.argv, s.addr, s.db)
		}
	}
	for _, argv := range [][]string{{"timecodin", "serve"}, {"/bin/sh", "-c", "timecodin serve"}, {"/usr/bin/timecodin", "serve", "-db", "x.db"}} {
		if _, err := serviceFrom("timecodin", argv, nil); err == nil {
			t.Errorf("%v: accepted", argv)
		}
	}
}
