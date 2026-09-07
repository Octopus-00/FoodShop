-- Ajoute l'événement historique utilisé lorsqu'un Admin confirme explicitement
-- le paiement d'une commande. La date et l'acteur sont conservés par les
-- colonnes created_at et created_by_user_id déjà présentes dans order_events.
-- Les colonnes de snapshot d'article restent NULL pour cet événement standard.
ALTER TYPE order_event_type ADD VALUE 'PAYMENT_RECEIVED';
