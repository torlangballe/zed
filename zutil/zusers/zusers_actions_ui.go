//go:build zui

package zusers

import (
	"github.com/torlangballe/zed/zui/zalert"
	"github.com/torlangballe/zed/zui/zimageview"
	"github.com/torlangballe/zed/zui/zmenu"
	"github.com/torlangballe/zed/zui/zwidgets"
	"github.com/torlangballe/zed/zutil/xrpc"
	"github.com/torlangballe/zed/zutil/zgeo"
)

func NewActionsIcon() *zimageview.XImageView {
	const (
		change = "change"
		logout = "logout"
	)
	actions := zimageview.XNew("user", "images/zcore/head-dark.png", zgeo.SizeD(18, 18))
	actions.DownsampleImages = true
	actions.SetDefaultLightenAmountForMode()
	actionMenu := zmenu.NewMenuList()
	actionMenu.CreateItemsFunc = func() []zmenu.MenuListItem {
		if CurrentUser.UserID == 0 {
			return []zmenu.MenuListItem{}
		}
		var items []zmenu.MenuListItem
		isAdmin := IsAdmin(CurrentUser.Permissions)
		if CurrentUser.UserID != 0 {
			user := CurrentUser.UserName
			if isAdmin {
				user += " " + AdminStar
			}
			items = append(items, zmenu.MenuListFuncAction(user, showProfile), zmenu.MenuListItemSeparator)
		}
		items = append(items,
			zmenu.MenuListFuncAction("Change Password…", changePassword),
			zmenu.MenuListFuncAction("Change "+UserNameType()+"…", changeUserName),
		)
		if isAdmin {
			items = append(items,
				zmenu.MenuListItemSeparator,
				zmenu.MenuListFuncAction("Show User List", showUserList),
			)
		}
		items = append(items,
			zmenu.MenuListItemSeparator,
			zmenu.MenuListFuncAction("Logout", logoutUser),
			zmenu.MenuListFuncAction("Help…", func() {
				zwidgets.DocumentationViewPresent("users.md", "", "", zwidgets.DocumentationViewDefaultModal, nil)
			}),
		)
		return items
	}
	actionMenu.Build(actions)
	actions.SubPart = actionMenu
	return actions
}

func changePassword() {
	title := "Enter a new password for user " + CurrentUser.UserName
	showDialogForTextEdit(true, false, "Password", "", title, func(newPassword string) {
		var change ChangeInfo
		change.NewString = newPassword
		change.UserID = CurrentUser.UserID
		err := xrpc.MainCaller().Call("UsersCalls.ChangePasswordForSelf", change, &CurrentUser.Token)
		if err != nil {
			zalert.ShowError(err)
			return
		}
		xrpc.MainClient().AuthToken = CurrentUser.Token
	})
}

func logoutUser() {
	go func() {
		err := xrpc.MainCaller().Call("UsersCalls.Logout", CurrentUser.UserName, nil)
		if err != nil {
			zalert.ShowError(err)
			return
		}
	}()
}

func changeUserName() {
	title := "Enter a new " + UserNameType() + " to change from " + CurrentUser.UserName
	showDialogForTextEdit(false, UserNameIsEmail, UserNameType(), "", title, func(newUserName string) {
		var change ChangeInfo
		change.NewString = newUserName
		change.UserID = CurrentUser.UserID
		err := xrpc.MainCaller().Call("UsersCalls.ChangeUserNameForSelf", change, nil)
		if err != nil {
			zalert.ShowError(err)
			return
		}
		CurrentUser.UserName = newUserName
	})
}

func showUserList() {
	go getAndShowUserList()
}

func showProfile() {

}
