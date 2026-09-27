import { AuthIdentityDto } from './auth-api.models';
import { AuthIdentity } from './auth.models';

// TypeScript ne valide pas le JSON à l'exécution. Ce point de passage centralise au
// moins la traduction du contrat API vers le modèle interne ; les réponses reçues
// comme `unknown`, ci-dessous, sont validées explicitement avant d'être exposées.
export function authIdentityFromDto(dto: AuthIdentityDto): AuthIdentity {
  return {
    userId: dto.id,
    email: dto.email,
    role: dto.role,
    customerType: dto.customer_type,
  };
}

export function forgotPasswordMessageFromDto(value: unknown): string {
  // La réponse publique doit conserver une forme exacte : accepter un objet partiel
  // ou enrichi ferait entrer un contrat serveur inattendu dans l'application.
  if (typeof value !== 'object' || value === null || Array.isArray(value)) {
    throw new Error('Invalid forgot password response');
  }
  const response = value as Record<string, unknown>;
  if (Object.keys(response).length !== 1 || typeof response['message'] !== 'string') {
    throw new Error('Invalid forgot password response');
  }
  return response['message'];
}
