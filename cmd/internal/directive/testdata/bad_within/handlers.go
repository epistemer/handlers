package shop

import "net/http"

type H struct{}

//h:key a.one
//h:method POST
//h:path /a/one
//h:desc One
//h:within 5x
func (h *H) One(w http.ResponseWriter, r *http.Request) error { return nil }

//h:key a.two
//h:method POST
//h:path /a/two
//h:desc Two
//h:within 0s
func (h *H) Two(w http.ResponseWriter, r *http.Request) error { return nil }

//h:key a.three
//h:method POST
//h:path /a/three
//h:desc Three
//h:within 25h
func (h *H) Three(w http.ResponseWriter, r *http.Request) error { return nil }

//h:key a.four
//h:method POST
//h:path /a/four
//h:desc Four
//h:within 1500ms
func (h *H) Four(w http.ResponseWriter, r *http.Request) error { return nil }

//h:key a.five
//h:method POST
//h:path /a/five
//h:desc Five
//h:auth public
//h:within 5m
func (h *H) Five(w http.ResponseWriter, r *http.Request) error { return nil }

//h:key a.six
//h:method POST
//h:path /a/six
//h:desc Six
//h:within 5m
//h:within 10m
func (h *H) Six(w http.ResponseWriter, r *http.Request) error { return nil }

//h:key a.seven
//h:method POST
//h:path /a/seven
//h:desc Seven
//h:auth session
//h:within 90s
func (h *H) Seven(w http.ResponseWriter, r *http.Request) error { return nil }

//h:key a.eight
//h:method DELETE
//h:path /a/eight
//h:desc Eight
//h:within 24h
func (h *H) Eight(w http.ResponseWriter, r *http.Request) error { return nil }
