import { Routes } from '@angular/router';
import { SessionsComponent } from './pages/sessions/sessions.component';
import { VncComponent } from './pages/vnc/vnc.component';
import { CreateSessionComponent } from './pages/create-session/create-session.component';

export const routes: Routes = [
  { path: '',              component: SessionsComponent },
  { path: 'session/:id/vnc', component: VncComponent },
  { path: 'create',        component: CreateSessionComponent },
  { path: '**',            redirectTo: '' },
];
