package orgedit

// SetProperty は :ID: が id の見出しかファイルの key を value にする。value が空な
// ら key を消す。
func SetProperty(root string, id, key, value string) ([]string, error) {
	return Update(root, func(f *Files) error {
		e, err := Find(f, id)
		if err != nil {
			return err
		}
		if value == "" {
			f.Write(e.Path, DeleteProperty(e.Src, e.Node, key))
			return nil
		}
		src, err := PutProperty(e.Src, e.Node, key, value)
		if err != nil {
			return err
		}
		f.Write(e.Path, src)
		return nil
	})
}
