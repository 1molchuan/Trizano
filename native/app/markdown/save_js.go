package markdown

// save downloads the image as the browser downloads a page's: the hub, of
// the page's origin, answers its download address as an attachment.
func (v *view) save(t *target) {
	if t.download[0] == '/' {
		v.c.OpenURL(v.o.Act.Hub().URL + t.download)
		return
	}
	v.c.OpenURL(t.download)
}
