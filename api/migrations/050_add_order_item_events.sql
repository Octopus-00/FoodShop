-- Étend l'historique des commandes avec les trois événements nécessaires à
-- une future édition des lignes d'une commande PENDING.
--
-- ALTER TYPE ... ADD VALUE ajoute une valeur à l'enum PostgreSQL existant sans
-- modifier ni supprimer les six valeurs historiques. Le Migration Runner rend
-- cette migration idempotente en enregistrant son nom dans schema_migrations :
-- le fichier entier n'est exécuté qu'une fois.
--
-- FoodShop utilise uniquement des migrations forward. Aucun rollback destructif
-- n'est créé, car PostgreSQL ne permet pas de retirer simplement une valeur enum.
ALTER TYPE order_event_type ADD VALUE 'ITEM_ADDED';
ALTER TYPE order_event_type ADD VALUE 'ITEM_UPDATED';
ALTER TYPE order_event_type ADD VALUE 'ITEM_REMOVED';
