import { Component } from '@angular/core';
import { RouterOutlet } from '@angular/router';

/**
 * Composant racine standalone de FoodShop.
 * Il reste volontairement minimal : son template fournit le `router-outlet` dans lequel
 * le Router affiche la page correspondant à l'URL courante.
 */
@Component({
  selector: 'app-root',
  imports: [RouterOutlet],
  templateUrl: './app.html',
  styleUrl: './app.scss'
})
export class App {}
