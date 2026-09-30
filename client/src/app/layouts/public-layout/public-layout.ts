import { Component } from '@angular/core';
import { RouterLink, RouterOutlet } from '@angular/router';

import { LanguageSwitcher } from '../../shared/language-switcher/language-switcher';

@Component({
  selector: 'app-public-layout',
  imports: [LanguageSwitcher, RouterLink, RouterOutlet],
  templateUrl: './public-layout.html',
  styleUrl: './public-layout.scss',
})
export class PublicLayout {}
