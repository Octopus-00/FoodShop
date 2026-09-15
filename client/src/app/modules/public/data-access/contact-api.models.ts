export interface ContactRequest {
  company: string;
  last_name: string;
  first_name: string;
  address: string;
  postal_locality: string;
  phone: string;
  email: string;
  message: string;
  privacy_accepted: true;
}

export interface ContactResponse {
  message: string;
}
