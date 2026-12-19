import type { Meta, StoryObj } from '@storybook/sveltekit';
import Catalog from './Catalog.svelte';

const meta = { title: 'Keenloom UI', component: Catalog } satisfies Meta<typeof Catalog>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Buttons: Story = { name: 'Кнопки', args: { example: 'buttons' } };
export const Statuses: Story = { name: 'Статусы', args: { example: 'statuses' } };
export const Fields: Story = { name: 'Секция формы', args: { example: 'fields' } };
export const Hub: Story = { name: 'Создание хаба', args: { example: 'hub' } };
export const Client: Story = { name: 'Подключение клиента', args: { example: 'client' } };
export const Edit: Story = { name: 'Редактирование клиента', args: { example: 'edit' } };
export const Header: Story = { name: 'Заголовок страницы', args: { example: 'header' } };
export const Menu: Story = { name: 'Меню действий', args: { example: 'menu' } };
export const Copy: Story = { name: 'Копирование адреса', args: { example: 'copy' } };
export const Services: Story = { name: 'Сервисы узла', args: { example: 'services' } };
