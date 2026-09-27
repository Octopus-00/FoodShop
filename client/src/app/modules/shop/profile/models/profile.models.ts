// Le profil contient les données métier affichables de l'Individual ; l'Identity de session sert
// séparément à authentifier et orienter la navigation.
export interface IndividualProfile {
  readonly customerNumber: string | null;
  readonly firstName: string;
  readonly lastName: string;
  readonly email: string;
  readonly phone: string | null;
  readonly address: string | null;
  readonly postalCode: string | null;
  readonly locality: string | null;
  readonly country: string | null;
}
