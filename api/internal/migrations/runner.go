// Le package migrations lit les fichiers SQL et applique les versions absentes de la base.
// Il est utilisé par api/cmd/server/main.go et api/cmd/migration-check/main.go.
package migrations

// Packages standards : context transmet le contexte ; fmt formate messages et erreurs ;
// os lit dossiers et fichiers ; filepath manipule les chemins ; sort ordonne les éléments ;
// strconv convertit du texte en nombres ; strings découpe et assemble les noms.
import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	// Dépendance externe pgx : connexion PostgreSQL, requêtes et transactions.
	"github.com/jackc/pgx/v5"
)

// type déclare Runner ; struct regroupe son état. La majuscule exporte le type.
// Les champs minuscules conn et dir restent privés au package.
type Runner struct {
	// *pgx.Conn est un pointeur : le Runner partage la connexion ouverte par database.Connect.
	// Cette connexion lui est fournie par un des exécutables ; il ne la ferme pas lui-même.
	conn *pgx.Conn
	// Chemin du dossier SQL, relatif au dossier de travail si aucun chemin absolu n’est fourni.
	dir string
}

// NewRunner reçoit connexion et dossier, puis retourne un pointeur vers le Runner.
// Appelée depuis les deux main.go sous api/cmd ; elle n’exécute aucune requête.
func NewRunner(conn *pgx.Conn, dir string) *Runner {
	// return renvoie le résultat ; & prend l’adresse du littéral de structure Runner{...}.
	// Les paires champ: valeur initialisent les champs avec les paramètres reçus.
	return &Runner{
		conn: conn,
		dir:  dir,
	}
}

// ListFiles est une méthode : (r *Runner) est son récepteur, utilisé via r.champ.
// Elle ne reçoit aucun argument explicite et retourne une slice de noms ([]string) et error.
// Run, plus bas dans ce fichier, l’appelle avant de parcourir les migrations.
func (r *Runner) ListFiles() ([]string, error) {
	// ReadDir retourne les entrées du dossier et une erreur.
	// := déclare les variables et déduit leurs types ; err est un nom conventionnel.
	// nil représente ici l’absence d’erreur ; if err != nil teste un échec.
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		// Errorf construit une erreur ; %w enveloppe l’erreur initiale en conservant sa cause.
		// On retourne nil comme slice et cette erreur, sans continuer la méthode.
		return nil, fmt.Errorf("read migrations directory: %w", err)
	}

	// make crée une slice vide de chaînes ; sa longueur initiale est 0.
	files := make([]string, 0)

	// for ... range parcourt les entrées ; _ ignore l’indice, entry reçoit l’élément.
	// continue passe directement à l’itération suivante pour ignorer une entrée.
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		// Name donne le nom ; filepath.Ext extrait l’extension, par exemple .sql.
		// Les fichiers d’une autre extension sont exclus.
		if filepath.Ext(entry.Name()) != ".sql" {
			continue
		}

		// append retourne la slice avec le nom ajouté ; = réaffecte files déjà déclarée.
		files = append(files, entry.Name())
	}

	// sort.Slice trie en place selon une fonction anonyme de comparaison.
	// i et j sont des indices int ; bool est le résultat vrai/faux de la comparaison.
	// La fonction peut lire files depuis le bloc englobant.
	// migrationOrder, définie plus bas, place notamment 011 avant 011_1.
	sort.Slice(files, func(i, j int) bool {
		return migrationOrder(files[i]) < migrationOrder(files[j])
	})

	// Succès : renvoyer les noms triés et aucune erreur.
	return files, nil
}

// IsApplied reçoit une version (nom SQL sans extension) et retourne présence + erreur.
// Appelée par Run ; elle consulte la table créée par api/migrations/033_create_schema_migrations.sql.
// Limite actuelle : cette table doit déjà exister avant le premier appel, même sur base vide.
func (r *Runner) IsApplied(version string) (bool, error) {
	// var déclare une variable ; la valeur initiale d’un bool est false.
	var exists bool

	// QueryRow prépare la lecture d’une ligne ; Scan lit le résultat et retourne l’erreur.
	// Background fournit un context.Context sans délai ni annulation (pas une tâche parallèle).
	// Les accents graves délimitent une chaîne SQL multiligne.
	// SELECT EXISTS retourne un booléen ; $1 reçoit version séparément du texte SQL.
	// Scan(&exists) reçoit l’adresse de exists pour y écrire le booléen obtenu.
	err := r.conn.QueryRow(
		context.Background(),
		`SELECT EXISTS (
			SELECT 1
			FROM schema_migrations
			WHERE version = $1
		)`,
		version,
	).Scan(&exists)

	if err != nil {
		return false, fmt.Errorf("check migration %s: %w", version, err)
	}

	return exists, nil
}

// MarkApplied insère une version dans le suivi et retourne error.
// Cette méthode n’a actuellement aucun appel dans FoodShop : Run fait cet INSERT dans sa transaction.
func (r *Runner) MarkApplied(version string) error {
	// Exec exécute une commande ; ses retours sont un compte rendu et une erreur.
	// _ ignore le compte rendu ; les valeurs associées à $1 évitent de concaténer du SQL.
	_, err := r.conn.Exec(
		context.Background(),
		`INSERT INTO schema_migrations (version)
		 VALUES ($1)`,
		version,
	)

	if err != nil {
		return fmt.Errorf("mark migration %s as applied: %w", version, err)
	}

	return nil
}

// ExecuteSQL reçoit le texte SQL et l’exécute directement sur la connexion.
// Elle retourne nil ou une erreur contextualisée ; aucun appel actuel dans FoodShop.
// Run utilise plutôt tx.Exec pour garder chaque migration dans une transaction.
func (r *Runner) ExecuteSQL(sql string) error {
	_, err := r.conn.Exec(context.Background(), sql)
	if err != nil {
		return fmt.Errorf("execute migration SQL: %w", err)
	}

	return nil
}

// ReadFile, appelée par Run, reçoit un nom de fichier et retourne son contenu texte et error.
func (r *Runner) ReadFile(filename string) (string, error) {
	// Join assemble le dossier et le nom selon les règles de chemins du système.
	path := filepath.Join(r.dir, filename)

	// ReadFile de os retourne des octets ([]byte) et une erreur de lecture éventuelle.
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read migration file %s: %w", filename, err)
	}

	// string(data) convertit les octets en texte ; nil signale le succès.
	return string(data), nil
}

// bootstrapSchemaMigrations amorce le registre avant le premier appel à IsApplied.
// Historiquement, 033_create_schema_migrations.sql crée uniquement cette table.
// Le bootstrap reproduit exactement ce DDL, puis enregistre 033 dans la même transaction :
// le Runner ne tente donc pas de rejouer le CREATE TABLE historique sur la table déjà créée.
// IF NOT EXISTS et ON CONFLICT rendent l'opération sûre sur une base déjà migrée.
func (r *Runner) bootstrapSchemaMigrations() error {
	tx, err := r.conn.Begin(context.Background())
	if err != nil {
		return fmt.Errorf("begin schema migrations bootstrap: %w", err)
	}

	_, err = tx.Exec(
		context.Background(),
		`CREATE TABLE IF NOT EXISTS schema_migrations (
			version VARCHAR(50) PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
	)
	if err != nil {
		_ = tx.Rollback(context.Background())
		return fmt.Errorf("create schema migrations table: %w", err)
	}

	_, err = tx.Exec(
		context.Background(),
		`INSERT INTO schema_migrations (version)
		 VALUES ('033_create_schema_migrations')
		 ON CONFLICT (version) DO NOTHING`,
	)
	if err != nil {
		_ = tx.Rollback(context.Background())
		return fmt.Errorf("record schema migrations bootstrap: %w", err)
	}

	if err := tx.Commit(context.Background()); err != nil {
		return fmt.Errorf("commit schema migrations bootstrap: %w", err)
	}

	return nil
}

// Run est appelée par les deux exécutables dans api/cmd ; elle retourne error.
// Elle applique chaque migration manquante dans sa propre transaction.
// Une migration déjà validée reste appliquée si une migration suivante échoue.
func (r *Runner) Run() error {
	// Le registre doit exister avant IsApplied, y compris sur une PostgreSQL totalement vide.
	if err := r.bootstrapSchemaMigrations(); err != nil {
		return err
	}

	// Les appels r.ListFiles, r.IsApplied et r.ReadFile visent les méthodes de ce fichier.
	files, err := r.ListFiles()
	if err != nil {
		return err
	}

	// Parcourir les fichiers dans l’ordre calculé ; _ ignore l’indice.
	for _, filename := range files {
		// TrimSuffix enlève seulement l’extension finale pour obtenir la version enregistrée.
		version := strings.TrimSuffix(filename, filepath.Ext(filename))

		applied, err := r.IsApplied(version)
		if err != nil {
			return err
		}

		// Si la version est déjà présente, continue évite de rejouer le SQL.
		// Le Runner suit les noms, pas une empreinte du contenu des fichiers.
		if applied {
			continue
		}

		sql, err := r.ReadFile(filename)
		if err != nil {
			return err
		}

		// Begin démarre une transaction PostgreSQL et retourne pgx.Tx et error.
		// tx est une interface de transaction ; les écritures ne sont validées qu’au Commit.
		tx, err := r.conn.Begin(context.Background())
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", version, err)
		}

		// Exécuter le SQL dans tx, pas directement sur conn.
		// = réaffecte err ; _ ignore le compte rendu de commande.
		_, err = tx.Exec(context.Background(), sql)
		if err != nil {
			// Rollback annule la transaction ; son erreur est ignorée pour retourner l’échec SQL initial.
			_ = tx.Rollback(context.Background())
			return fmt.Errorf("execute migration %s: %w", version, err)
		}

		// Enregistrer la version dans la même transaction que le schéma modifié.
		// Ainsi, le SQL et son enregistrement sont validés ensemble, ou annulés ensemble.
		_, err = tx.Exec(
			context.Background(),
			`INSERT INTO schema_migrations (version)
             VALUES ($1)`,
			version,
		)
		if err != nil {
			_ = tx.Rollback(context.Background())
			return fmt.Errorf("record migration %s: %w", version, err)
		}

		// Commit valide la transaction. L’initialisation avant ; crée un err local au if.
		// Une erreur de validation est propagée au main appelant.
		if err := tx.Commit(context.Background()); err != nil {
			return fmt.Errorf("commit migration %s: %w", version, err)
		}

		// Printf affiche le fichier validé : %s insère le nom, \n ajoute un saut de ligne.
		fmt.Printf("Migration applied: %s\n", filename)
	}

	return nil
}

// migrationOrder est privée (minuscule) et appelée par ListFiles dans ce fichier.
// Elle reçoit un nom et retourne une clé textuelle comparable, sans modifier le fichier.
// Les préfixes numériques sont complétés par des zéros pour conserver l’ordre numérique.
func migrationOrder(filename string) string {
	base := strings.TrimSuffix(filename, filepath.Ext(filename))

	// Split découpe le nom sans extension en une slice de morceaux séparés par _.
	parts := strings.Split(base, "_")

	// Valeur de repli si le premier morceau ne se convertit pas en entier.
	number := 0
	// len donne la longueur ; parts[0] accède au premier élément (indices à partir de zéro).
	if len(parts) > 0 {
		// Atoi convertit une chaîne en int et retourne une erreur éventuelle.
		// == compare l’égalité ; on conserve 0 si la conversion échoue.
		parsed, err := strconv.Atoi(parts[0])
		if err == nil {
			number = parsed
		}
	}

	suffix := ""
	if len(parts) > 1 {
		// parts[1:] prend les éléments à partir de l’indice 1 ; Join les réunit avec _.
		suffix = strings.Join(parts[1:], "_")
	}

	subNumber := 0
	if suffix != "" {
		// SplitN limite le découpage à deux morceaux pour isoler une sous-version éventuelle.
		subParts := strings.SplitN(suffix, "_", 2)
		parsed, err := strconv.Atoi(subParts[0])
		if err == nil {
			subNumber = parsed
			if len(subParts) > 1 {
				suffix = subParts[1]
			} else {
				// else traite l’autre cas : une sous-version numérique sans suffixe descriptif.
				suffix = ""
			}
		}
	}

	// Sprintf retourne du texte ; %010d écrit un entier sur au moins 10 chiffres avec des zéros.
	// La sous-version vaut 0 pour 011_stock_movements et 1 pour 011_1_fix..., donc 011 passe avant 011_1.
	return fmt.Sprintf("%010d_%010d_%s", number, subNumber, suffix)
}
