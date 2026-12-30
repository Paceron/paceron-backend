// Achica las fotos de perfil y los íconos de equipo subidos antes de que el
// backend los optimizara, y les pone caché largo.
//
//	go run ./cmd/api/scripts/optimize_media           # informa, no cambia nada
//	go run ./cmd/api/scripts/optimize_media --apply   # reemplaza los archivos
//
// Usa el mismo stage que el backend (testing por default). El original se pierde
// al reemplazarlo. Es seguro repetirlo: lo que ya está optimizado se saltea.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"simple-arq-golang/cmd/api/config"
	"simple-arq-golang/cmd/api/infrastructure/postgresdb"
	"simple-arq-golang/cmd/api/restclients/storageclient"
	"simple-arq-golang/cmd/api/services"
)

type source struct{ table, keyColumn, dateColumn string }

type row struct {
	ID  int64
	Key string
}

func main() {
	apply := flag.Bool("apply", false, "reemplaza los archivos (sin esto solo informa)")
	flag.Parse()
	if err := run(*apply); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(apply bool) error {
	ctx := context.Background()
	fmt.Println("stage:", config.ResolvedStage(), " aplicar:", apply)
	// Conexión directa y no ConfigDB: este comando no tiene que migrar el esquema.
	db, err := gorm.Open(postgres.Open(postgresdb.ConnString(config.MyDB)), &gorm.Config{})
	if err != nil {
		return err
	}
	st := config.MyStorage
	client, err := storageclient.New(ctx, storageclient.Options{
		Endpoint: st.Endpoint, Region: st.Region, AccessKeyID: st.AccessKeyID, SecretAccessKey: st.SecretAccessKey,
		Bucket: st.Bucket, ForcePathStyle: st.ForcePathStyle, PublicBaseURL: st.PublicBaseURL,
	})
	if err != nil {
		return err
	}
	base := storageclient.PublicBaseURL(st.Endpoint, st.Bucket, st.PublicBaseURL)

	for _, src := range []source{{"users", "photo_key", "photo_updated_at"}, {"teams", "icon_key", "icon_updated_at"}} {
		var rows []row
		if err := db.Table(src.table).Select("id, " + src.keyColumn + " AS key").
			Where("COALESCE(" + src.keyColumn + ", '') <> ''").Order("id").Scan(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			if err := process(ctx, db, client, base, src, r, apply); err != nil {
				fmt.Printf("  %-28s ERROR %v\n", r.Key, err)
			}
		}
	}
	return nil
}

func process(ctx context.Context, db *gorm.DB, client storageclient.StorageClientInterface, base string, src source, r row, apply bool) error {
	content, cached, err := download(base + "/" + r.Key + fmt.Sprintf("?optimize=%d", time.Now().Unix()))
	if err != nil {
		return err
	}
	if cached {
		fmt.Printf("  %-28s ya optimizada\n", r.Key)
		return nil
	}
	out, contentType, ext, err := services.OptimizePhoto(content)
	if err != nil {
		return err
	}
	fmt.Printf("  %-28s %7d KB a %5d KB\n", r.Key, len(content)/1024, len(out)/1024)
	if !apply {
		return nil
	}
	key := r.Key[:strings.LastIndex(r.Key, ".")+1] + ext
	if err := client.Upload(ctx, key, out, contentType); err != nil {
		return err
	}
	if err := db.Table(src.table).Where("id = ?", r.ID).
		Updates(map[string]any{src.keyColumn: key, src.dateColumn: time.Now().UTC()}).Error; err != nil {
		return err
	}
	if key != r.Key {
		return client.Delete(ctx, r.Key)
	}
	return nil
}

func download(url string) (content []byte, cached bool, err error) {
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Get(url)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	content, err = io.ReadAll(io.LimitReader(resp.Body, services.MaxPhotoSizeBytes))
	return content, strings.Contains(resp.Header.Get("Cache-Control"), "31536000"), err
}
