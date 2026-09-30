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
  captcha_id: string;
  captcha_answer: string;
}

export interface ContactResponse {
  message: string;
}

export interface ContactCaptcha {
  id: string;
  imageSrc: string;
  expiresInSeconds: number;
}
